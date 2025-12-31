package handlers

import (
	"apex-flow/engine"
	"apex-flow/storage"
	"log"
)

// Канал, в который API будет кидать новые ордера
var OrderQueue = make(chan *engine.Order, 1000)

// Ссылка на книгу ордеров (инициализируем в server.go)
var OrderBook *engine.OrderBook

// StartMatchingWorker запускает бесконечный цикл обработки
func StartMatchingWorker() {
	log.Println("🚀 Matching Worker запущен и ждет заявок...")
	
	for order := range OrderQueue {
		// 1. Скармливаем ордер движку
		trades := OrderBook.ProcessOrder(order)

		// 2. Обрабатываем сделки
		for _, trade := range trades {
			// Двигаем деньги в БД
			err := storage.ProcessTrade(trade.BuyerID, trade.SellerID, trade.Amount, trade.Price)
			if err != nil {
				log.Printf("🔥 Ошибка транзакции: %v", err)
				continue 
			}

			// Обновляем статусы ордеров в БД
			storage.UpdateOrder(trade.MakerOrderID, trade.Amount)
			storage.UpdateOrder(trade.TakerOrderID, trade.Amount)
		}

		// --- НОВОЕ: ШАГ 2.1. ЕСЛИ БЫЛИ СДЕЛКИ — ПРОВЕРЯЕМ СТОПЫ ---
		if len(trades) > 0 {
			lastPrice := trades[len(trades)-1].Price // Цена последней сделки
			
			// Ищем сработавшие стопы
			activatedOrders := OrderBook.TriggerStopOrders(lastPrice)
			
			// Если кто-то проснулся — кидаем их обратно в очередь на исполнение!
			for _, stopOrder := range activatedOrders {
				log.Printf("🔔 Сработал Stop-Order #%d по цене %f", stopOrder.ID, lastPrice)
				
				// Используем горутину, чтобы не заблокировать воркер, если очередь полна
				go func(o *engine.Order) {
					OrderQueue <- o
				}(stopOrder)
			}
		}
		// --- КОНЕЦ ВСТАВКИ ---

		// 3. Рассылаем обновления через WebSocket всем подключенным
		broadcastUpdate := map[string]interface{}{
			"type":        "update",
			"bids":        OrderBook.Bids,
			"asks":        OrderBook.Asks,
			"last_trades": trades, 
		}
		
		select {
		case Broadcast <- broadcastUpdate:
		default:
		}
	}
}