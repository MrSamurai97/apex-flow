package engine

import (
	"sort"
)

type OrderBook struct {
	Bids       []*Order
	Asks       []*Order
	StopOrders []*Order // Хранилище для отложенных ордеров
}

func NewOrderBook() *OrderBook {
	return &OrderBook{
		Bids:       []*Order{},
		Asks:       []*Order{},
		StopOrders: []*Order{},
	}
}

func (ob *OrderBook) ProcessOrder(order *Order) []Trade {
	// Если это Стоп-ордер (есть StopPrice), не исполняем сразу, а сохраняем
	if order.StopPrice > 0 {
		ob.StopOrders = append(ob.StopOrders, order)
		return nil // Сделок пока нет, ордер ждет своей цены
	}

	var trades []Trade
	if order.Type == "market" {
		trades = ob.processMarketOrder(order)
	} else if order.Side == "buy" {
		trades = ob.processLimitBuy(order)
	} else {
		trades = ob.processLimitSell(order)
	}
	return trades
}

// TriggerStopOrders проверяет, сработали ли стопы по текущей цене (lastPrice)
func (ob *OrderBook) TriggerStopOrders(lastPrice float64) []*Order {
	var activated []*Order
	var remaining []*Order

	for _, order := range ob.StopOrders {
		isTriggered := false

		if order.Side == "sell" {
			// Stop-Loss Sell: цена УПАЛА ниже или равна порогу
			if lastPrice <= order.StopPrice {
				isTriggered = true
			}
		} else {
			// Stop-Buy: цена ВЫРОСЛА выше или равна порогу
			if lastPrice >= order.StopPrice {
				isTriggered = true
			}
		}

		if isTriggered {
			// Активируем как рыночный ордер для гарантированного исполнения
			order.Type = "market"
			order.StopPrice = 0 
			activated = append(activated, order)
		} else {
			remaining = append(remaining, order)
		}
	}

	ob.StopOrders = remaining
	return activated
}

func (ob *OrderBook) processLimitBuy(order *Order) []Trade {
	var trades []Trade
	for len(ob.Asks) > 0 && ob.Asks[0].Price <= order.Price && order.Amount > 0 {
		bestAsk := ob.Asks[0]
		if bestAsk.UserID == order.UserID {
			break
		}

		tradeAmount := order.Amount
		if bestAsk.Amount < tradeAmount {
			tradeAmount = bestAsk.Amount
		}

		trades = append(trades, Trade{
			BuyerID:      order.UserID,
			SellerID:     bestAsk.UserID,
			MakerOrderID: bestAsk.ID,
			TakerOrderID: order.ID,
			Amount:       tradeAmount,
			Price:        bestAsk.Price,
		})

		order.Amount -= tradeAmount
		bestAsk.Amount -= tradeAmount
		if bestAsk.Amount <= 0 {
			ob.Asks = ob.Asks[1:]
		}
	}

	if order.Amount > 0 {
		ob.Bids = append(ob.Bids, order)
		ob.SortOrders()
	}
	return trades
}

func (ob *OrderBook) processLimitSell(order *Order) []Trade {
	var trades []Trade
	for len(ob.Bids) > 0 && ob.Bids[0].Price >= order.Price && order.Amount > 0 {
		bestBid := ob.Bids[0]
		if bestBid.UserID == order.UserID {
			break
		}

		tradeAmount := order.Amount
		if bestBid.Amount < tradeAmount {
			tradeAmount = bestBid.Amount
		}

		trades = append(trades, Trade{
			BuyerID:      bestBid.UserID,
			SellerID:     order.UserID,
			MakerOrderID: bestBid.ID,
			TakerOrderID: order.ID,
			Amount:       tradeAmount,
			Price:        bestBid.Price,
		})

		order.Amount -= tradeAmount
		bestBid.Amount -= tradeAmount
		if bestBid.Amount <= 0 {
			ob.Bids = ob.Bids[1:]
		}
	}

	if order.Amount > 0 {
		ob.Asks = append(ob.Asks, order)
		ob.SortOrders()
	}
	return trades
}

func (ob *OrderBook) processMarketOrder(order *Order) []Trade {
	var trades []Trade
	if order.Side == "buy" {
		for len(ob.Asks) > 0 && order.Amount > 0 {
			bestAsk := ob.Asks[0]
			tradeAmount := order.Amount
			if bestAsk.Amount < tradeAmount {
				tradeAmount = bestAsk.Amount
			}

			trades = append(trades, Trade{
				BuyerID:      order.UserID,
				SellerID:     bestAsk.UserID,
				MakerOrderID: bestAsk.ID,
				TakerOrderID: order.ID,
				Amount:       tradeAmount,
				Price:        bestAsk.Price,
			})

			order.Amount -= tradeAmount
			bestAsk.Amount -= tradeAmount
			if bestAsk.Amount <= 0 {
				ob.Asks = ob.Asks[1:]
			}
		}
	} else {
		for len(ob.Bids) > 0 && order.Amount > 0 {
			bestBid := ob.Bids[0]
			tradeAmount := order.Amount
			if bestBid.Amount < tradeAmount {
				tradeAmount = bestBid.Amount
			}

			trades = append(trades, Trade{
				BuyerID:      bestBid.UserID,
				SellerID:     order.UserID,
				MakerOrderID: bestBid.ID,
				TakerOrderID: order.ID,
				Amount:       tradeAmount,
				Price:        bestBid.Price,
			})

			order.Amount -= tradeAmount
			bestBid.Amount -= tradeAmount
			if bestBid.Amount <= 0 {
				ob.Bids = ob.Bids[1:]
			}
		}
	}
	return trades
}

func (ob *OrderBook) SortOrders() {
	sort.Slice(ob.Bids, func(i, j int) bool { return ob.Bids[i].Price > ob.Bids[j].Price })
	sort.Slice(ob.Asks, func(i, j int) bool { return ob.Asks[i].Price < ob.Asks[j].Price })
}

func (ob *OrderBook) CancelOrder(id int) *Order {
	var canceled *Order
	// Проверка в Bids
	for i, o := range ob.Bids {
		if o.ID == id {
			canceled = o
			ob.Bids = append(ob.Bids[:i], ob.Bids[i+1:]...)
			return canceled
		}
	}
	// Проверка в Asks
	for i, o := range ob.Asks {
		if o.ID == id {
			canceled = o
			ob.Asks = append(ob.Asks[:i], ob.Asks[i+1:]...)
			return canceled
		}
	}
	// Проверка в StopOrders
	for i, o := range ob.StopOrders {
		if o.ID == id {
			canceled = o
			ob.StopOrders = append(ob.StopOrders[:i], ob.StopOrders[i+1:]...)
			return canceled
		}
	}
	return nil
}

func (ob *OrderBook) RestoreOrder(order *Order) {
	if order.StopPrice > 0 {
		ob.StopOrders = append(ob.StopOrders, order)
		return
	}
	if order.Side == "buy" {
		ob.Bids = append(ob.Bids, order)
	} else {
		ob.Asks = append(ob.Asks, order)
	}
	ob.SortOrders()
}