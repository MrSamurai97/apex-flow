package engine

import (
	"testing"
)

// TestLimitMatch проверяет, что лимитные ордера сводятся корректно
func TestLimitMatch(t *testing.T) {
	// 1. Создаем пустой стакан
	ob := NewOrderBook()

	// 2. Создаем ордер на ПРОДАЖУ (Sell) 1 BTC за 60,000
	sellOrder := &Order{ID: 1, UserID: 10, Side: "sell", Type: "limit", Price: 60000, Amount: 1.0}
	trades1 := ob.ProcessOrder(sellOrder)

	// Проверка: сделок быть не должно, ордер должен встать в стакан
	if len(trades1) != 0 {
		t.Errorf("Ожидалось 0 сделок, получено %d", len(trades1))
	}
	if len(ob.Asks) != 1 {
		t.Errorf("Ордер должен быть добавлен в Asks")
	}

	// 3. Создаем встречный ордер на ПОКУПКУ (Buy) 0.5 BTC за 60,000
	buyOrder := &Order{ID: 2, UserID: 20, Side: "buy", Type: "limit", Price: 60000, Amount: 0.5}
	trades2 := ob.ProcessOrder(buyOrder)

	// Проверка: должна быть 1 сделка
	if len(trades2) != 1 {
		t.Fatalf("Ожидалась 1 сделка, получено %d", len(trades2))
	}

	trade := trades2[0]
	if trade.Amount != 0.5 {
		t.Errorf("Объем сделки неверный. Ждали 0.5, получили %f", trade.Amount)
	}
	if trade.Price != 60000 {
		t.Errorf("Цена сделки неверная. Ждали 60000, получили %f", trade.Price)
	}

	// Проверяем остатки в стакане
	// У продавца должно остаться 0.5 BTC (1.0 - 0.5)
	if ob.Asks[0].Amount != 0.5 {
		t.Errorf("Остаток в стакане неверный. Ждали 0.5, получили %f", ob.Asks[0].Amount)
	}
}

// TestMarketOrder проверяет рыночные ордера
func TestMarketOrder(t *testing.T) {
	ob := NewOrderBook()
	
	// Наполняем стакан продавцами: 1 BTC по 100, 1 BTC по 200
	ob.ProcessOrder(&Order{ID: 1, Side: "sell", Type: "limit", Price: 100, Amount: 1})
	ob.ProcessOrder(&Order{ID: 2, Side: "sell", Type: "limit", Price: 200, Amount: 1})

	// Приходит "кит" и покупает по рынку 1.5 BTC
	marketBuy := &Order{ID: 3, Side: "buy", Type: "market", Amount: 1.5}
	trades := ob.ProcessOrder(marketBuy)

	// Должно быть 2 сделки: 
	// 1. Купил 1 BTC по 100
	// 2. Купил 0.5 BTC по 200
	if len(trades) != 2 {
		t.Fatalf("Ожидалось 2 сделки, получено %d", len(trades))
	}

	if trades[0].Price != 100 || trades[1].Price != 200 {
		t.Error("Цены исполнения некорректны")
	}

	// Проверяем, что дешевый ордер исчез, а дорогой уменьшился
	if len(ob.Asks) != 1 {
		t.Error("В стакане должен остаться 1 ордер")
	}
	if ob.Asks[0].Amount != 0.5 {
		t.Error("Остаток второго ордера должен быть 0.5")
	}
}