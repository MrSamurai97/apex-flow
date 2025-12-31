package handlers

import (
	"apex-flow/storage"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type DepositRequest struct {
	Currency string  `json:"currency" binding:"required"` // USD, BTC
	Amount   float64 `json:"amount" binding:"required"`
}

// WithdrawRequest описывает данные для вывода средств
type WithdrawRequest struct {
	Currency string  `json:"currency" binding:"required"`
	Amount   float64 `json:"amount" binding:"required"`
	Address  string  `json:"address" binding:"required"` // Внешний адрес кошелька
}

func Deposit(c *gin.Context) {
	// 1. Узнаем ID пользователя
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}
	uid := userID.(int)

	var req DepositRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверные данные"})
		return
	}

	// ЛОГ: Видим попытку пополнения
	fmt.Printf("💰 [DEPOSIT] Юзер %d пополняет %s на сумму %.4f\n", uid, req.Currency, req.Amount)

	// 2. Начисляем деньги в БД
	err := storage.AddBalance(uid, req.Currency, req.Amount)
	if err != nil {
		fmt.Printf("❌ [DEPOSIT] Ошибка в БД для юзера %d: %v\n", uid, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка пополнения"})
		return
	}

	// 3. Узнаем новый баланс для ответа
	newBalance, _ := storage.GetBalance(uid, req.Currency)

	c.JSON(http.StatusOK, gin.H{
		"message":  "Баланс успешно пополнен",
		"currency": req.Currency,
		"balance":  newBalance,
	})
}

// Withdraw обрабатывает запрос на вывод средств
func Withdraw(c *gin.Context) {
	// 1. Получаем ID пользователя из контекста авторизации
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}
	uid := userID.(int)

	var req WithdrawRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Некорректные данные для вывода"})
		return
	}

	if req.Amount <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Сумма вывода должна быть больше 0"})
		return
	}

	// 2. Списываем средства через storage
	// Метод Withdraw в storage уже проверяет наличие баланса
	err := storage.Withdraw(uid, req.Currency, req.Amount)
	if err != nil {
		fmt.Printf("⚠️ [WITHDRAW] Отказ: юзер %d, недостаточно %s (%.4f)\n", uid, req.Currency, req.Amount)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Недостаточно средств на балансе"})
		return
	}

	// ЛОГ: Успешное списание
	fmt.Printf("💸 [WITHDRAW] Юзер %d вывел %.4f %s на адрес %s\n", uid, req.Amount, req.Currency, req.Address)

	// 3. Эмуляция перевода (в продакшене здесь вызов внешнего сервиса)
	
	c.JSON(http.StatusOK, gin.H{
		"message":    "Заявка на вывод принята и обработана",
		"currency":   req.Currency,
		"amount":     req.Amount,
		"to_address": req.Address,
	})
}

func Balance(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}
	uid := userID.(int)
	
	usd, _ := storage.GetBalance(uid, "USD")
	btc, _ := storage.GetBalance(uid, "BTC")

	c.JSON(http.StatusOK, gin.H{
		"USD": usd,
		"BTC": btc,
	})
}