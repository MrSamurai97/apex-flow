package main

import (
	"apex-flow/engine"
	"apex-flow/handlers"
	"apex-flow/storage"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// Глобальный экземпляр книги ордеров
var orderBook = engine.NewOrderBook()

// OrderRequest расширен полем StopPrice для поддержки Stop-Loss и Stop-Limit
type OrderRequest struct {
	Side      string  `json:"side" binding:"required"`      // buy или sell
	Type      string  `json:"type" binding:"required"`      // limit или market
	Price     float64 `json:"price"`                        // Цена исполнения
	Amount    float64 `json:"amount" binding:"required"`    // Количество
	StopPrice float64 `json:"stop_price"`                   // Цена триггера (0 если не стоп-ордер)
}

func main() {
	// 1. Инициализация базы данных
	storage.InitDB()

	// 2. Синхронизируем глобальную переменную в хендлерах
	handlers.OrderBook = orderBook

	// 3. Восстановление состояния системы после перезапуска
	log.Println("♻️ Восстановление состояния биржи из БД...")
	dbOrders, err := storage.LoadAllOpenOrders()
	if err != nil {
		log.Fatal("❌ Ошибка загрузки ордеров при старте: ", err)
	}

	count := 0
	for _, dbo := range dbOrders {
		engineOrder := &engine.Order{
			ID:        dbo.ID,
			UserID:    dbo.UserID,
			Side:      dbo.Side,
			Type:      dbo.Type,
			Price:     dbo.Price,
			Amount:    dbo.Remaining,
			Timestamp: dbo.Timestamp,
			StopPrice: dbo.StopPrice, // <--- ВОССТАНАВЛИВАЕМ СТОП-ЦЕНУ ИЗ БД
		}
		orderBook.RestoreOrder(engineOrder)
		count++
	}

	orderBook.SortOrders()
	log.Printf("✅ Состояние восстановлено. Загружено ордеров: %d", count)

	// 4. Настройка веб-сервера Gin
	r := gin.Default()

	// Настройка CORS для работы с фронтендом
	r.Use(cors.New(cors.Config{
		AllowAllOrigins:  true,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	// Публичные маршруты
	r.POST("/register", handlers.Register)
	r.POST("/login", handlers.Login)
	r.GET("/orderbook", getOrderBook)
	r.GET("/candles", getCandles)
	r.GET("/ws", handlers.HandleConnections)

	// Защищенные маршруты (требуют JWT)
	protected := r.Group("/")
	protected.Use(handlers.AuthMiddleware())
	{
		protected.POST("/order", placeOrder)
		protected.DELETE("/order/:id", cancelOrder)
		protected.GET("/balance", handlers.Balance)
		protected.GET("/my-orders", getMyOpenOrders)
		protected.POST("/deposit", handlers.Deposit)
		protected.POST("/withdraw", handlers.Withdraw)
	}

	fmt.Println("🚀 Биржа ApexFlow API запущена на :8080")
	
	// Запуск фоновых процессов
	go handlers.StartBroadcasting()   // WebSocket рассылка
	go handlers.StartMatchingWorker() // Движок матчинга и стоп-ордеров
	
	// Начальная рассылка стакана
	handlers.BroadcastOrderBook(orderBook.Bids, orderBook.Asks)

	r.Run(":8080")
}

// --- ОБРАБОТЧИКИ (HANDLERS) ---

func placeOrder(c *gin.Context) {
	userID := c.MustGet("userID").(int)
	var req OrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Amount <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Количество должно быть больше 0"})
		return
	}

	// 1. Валидация баланса и резервирование средств
	if req.Side == "buy" {
		cost := req.Price * req.Amount
		res, err := storage.DB.Exec(`UPDATE accounts SET balance = balance - $1 WHERE user_id = $2 AND currency = 'USD' AND balance >= $1`, cost, userID)
		if err != nil {
			log.Printf("DB error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка базы данных"})
			return
		}
		rows, _ := res.RowsAffected()
		if rows == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Недостаточно USD для создания ордера"})
			return
		}
	} else {
		res, err := storage.DB.Exec(`UPDATE accounts SET balance = balance - $1 WHERE user_id = $2 AND currency = 'BTC' AND balance >= $1`, req.Amount, userID)
		if err != nil {
			log.Printf("DB error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка базы данных"})
			return
		}
		rows, _ := res.RowsAffected()
		if rows == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Недостаточно BTC на балансе"})
			return
		}
	}

	timestamp := time.Now().Unix()
	
	// 2. Сохранение в БД (Добавлен req.StopPrice)
	dbID, err := storage.SaveOrder(userID, req.Side, req.Type, req.Price, req.Amount, req.StopPrice, timestamp)
	if err != nil {
		log.Printf("❌ Ошибка записи ордера в БД: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка записи в БД"})
		return
	}

	// 3. Создание объекта ордера для движка
	newOrder := &engine.Order{
		ID:        dbID,
		UserID:    userID,
		Side:      req.Side,
		Type:      req.Type,
		Price:     req.Price,
		Amount:    req.Amount,
		Timestamp: timestamp,
		StopPrice: req.StopPrice, // <--- ПЕРЕДАЕМ STOP PRICE В ДВИЖОК
	}

	// 4. Отправка в очередь на обработку (воркеру)
	select {
	case handlers.OrderQueue <- newOrder:
		log.Printf("📥 [QUEUED] Order %d (Stop: %.2f) отправлен в воркер", dbID, req.StopPrice)
	default:
		log.Printf("⚠️ [OVERLOAD] Очередь переполнена!")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Система перегружена"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Ордер принят в обработку",
		"id":      dbID,
		"status":  "queued",
		"is_stop": req.StopPrice > 0,
	})
}

func cancelOrder(c *gin.Context) {
	userID := c.MustGet("userID").(int)
	orderIDStr := c.Param("id")
	orderID, err := strconv.Atoi(orderIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный ID ордера"})
		return
	}

	order := orderBook.CancelOrder(orderID)
	if order == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ордер не найден или уже исполнен"})
		return
	}

	if order.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"error": "Доступ запрещен"})
		return
	}

	if order.Side == "buy" {
		refundUSD := order.Price * order.Amount
		storage.DB.Exec(`UPDATE accounts SET balance = balance + $1 WHERE user_id = $2 AND currency = 'USD'`, refundUSD, userID)
	} else {
		refundBTC := order.Amount
		storage.DB.Exec(`UPDATE accounts SET balance = balance + $1 WHERE user_id = $2 AND currency = 'BTC'`, refundBTC, userID)
	}

	storage.CancelOrderDB(orderID)
	handlers.BroadcastOrderBook(orderBook.Bids, orderBook.Asks)

	c.JSON(http.StatusOK, gin.H{"message": "Ордер отменен, средства возвращены"})
}

func getMyOpenOrders(c *gin.Context) {
	userID := c.MustGet("userID").(int)
	orders, err := storage.GetOpenOrders(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка БД"})
		return
	}
	c.JSON(http.StatusOK, orders)
}

func getOrderBook(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"bids": orderBook.Bids, "asks": orderBook.Asks})
}

func getCandles(c *gin.Context) {
	candles, err := storage.GetCandles()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка свечей"})
		return
	}
	c.JSON(http.StatusOK, candles)
}