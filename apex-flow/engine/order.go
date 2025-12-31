package engine

import "fmt"

type Trade struct {
	BuyerID      int     `json:"buyer_id"`
	SellerID     int     `json:"seller_id"`
	MakerOrderID int     `json:"maker_order_id"`
	TakerOrderID int     `json:"taker_order_id"`
	Amount       float64 `json:"amount"`
	Price        float64 `json:"price"`
}

type Order struct {
	ID        int     `json:"id"`
	UserID    int     `json:"user_id"` 
	Side      string  `json:"side"`    
	Type      string  `json:"type"`    
	Price     float64 `json:"price"`   
	Amount    float64 `json:"amount"`
	Timestamp int64   `json:"timestamp"`
	StopPrice float64 `json:"stop_price"` // Цена активации (триггер)
}

func (o *Order) String() string {
	return fmt.Sprintf("[%s ID:%d User:%d %s %.4f @ %.2f]", o.Type, o.ID, o.UserID, o.Side, o.Amount, o.Price)
}