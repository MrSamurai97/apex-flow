package handlers

import (
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// clients хранит активные соединения
var clients = make(map[*websocket.Conn]bool)
var mutex = &sync.Mutex{}

// Broadcast — канал, через который проходят все данные для отправки на фронтенд
var Broadcast = make(chan interface{}, 100)

func HandleConnections(c *gin.Context) {
	ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Println("❌ Ошибка обновления до WebSocket:", err)
		return
	}
	defer ws.Close()

	mutex.Lock()
	clients[ws] = true
	mutex.Unlock()

	log.Printf("🔌 Новый клиент подключен. Всего клиентов: %d", len(clients))

	for {
		var msg interface{}
		// Читаем сообщения (хотя в нашей бирже клиент в основном только слушает)
		if err := ws.ReadJSON(&msg); err != nil {
			mutex.Lock()
			delete(clients, ws)
			mutex.Unlock()
			log.Println("🔌 Клиент отключился")
			break
		}
	}
}

// StartBroadcasting запускает бесконечный цикл рассылки из канала всем клиентам
func StartBroadcasting() {
	log.Println("📡 Система трансляций WebSocket запущена")
	for msg := range Broadcast {
		mutex.Lock()
		for client := range clients {
			if err := client.WriteJSON(msg); err != nil {
				log.Printf("⚠️ Ошибка отправки сообщения клиенту: %v", err)
				client.Close()
				delete(clients, client)
			}
		}
		mutex.Unlock()
	}
}

// BroadcastOrderBook отправляет текущий стакан (Bids и Asks)
func BroadcastOrderBook(bids interface{}, asks interface{}) {
	Broadcast <- map[string]interface{}{
		"type": "orderbook",
		"bids": bids,
		"asks": asks,
	}
}

// BroadcastTrade отправляет информацию о свершившейся сделке для обновления графика
func BroadcastTrade(price float64, amount float64) {
	Broadcast <- map[string]interface{}{
		"type":   "trade",
		"price":  price,
		"amount": amount,
		"time":   time.Now().Format(time.RFC3339),
	}
}