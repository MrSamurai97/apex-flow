package handlers

import (
	"apex-flow/storage"
	"net/http"
	"github.com/gin-gonic/gin"
)

func GetCandles(c *gin.Context) {
	candles, err := storage.GetCandles()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка получения свечей"})
		return
	}
	// Если сделок еще не было, вернем пустой список
	if candles == nil {
		candles = []storage.Candle{}
	}
	c.JSON(http.StatusOK, candles)
}

type TradeHistory struct {
	Price     float64 `json:"price"`
	Amount    float64 `json:"amount"`
	Timestamp string  `json:"timestamp"`
}

func GetRecentTrades(c *gin.Context) {
	rows, err := storage.DB.Query(`SELECT price, amount, timestamp FROM trades ORDER BY timestamp DESC LIMIT 50`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	var history []TradeHistory
	for rows.Next() {
		var t TradeHistory
		rows.Scan(&t.Price, &t.Amount, &t.Timestamp)
		history = append(history, t)
	}

	c.JSON(http.StatusOK, history)
}