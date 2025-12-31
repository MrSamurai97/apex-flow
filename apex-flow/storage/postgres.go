package storage

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq"
)

var DB *sql.DB

func InitDB() {
	dbHost := os.Getenv("DB_HOST")
	if dbHost == "" { dbHost = "localhost" }
	dbUser := os.Getenv("DB_USER")
	if dbUser == "" { dbUser = "user" }
	dbPass := os.Getenv("DB_PASSWORD")
	if dbPass == "" { dbPass = "password" }

	connStr := fmt.Sprintf("host=%s user=%s password=%s dbname=apex_db port=5432 sslmode=disable",
		dbHost, dbUser, dbPass)

	var err error
	DB, err = sql.Open("postgres", connStr)
	if err != nil { log.Fatal("Ошибка подключения к БД:", err) }

	if err = DB.Ping(); err != nil { log.Fatal("База данных недоступна:", err) }

	fmt.Printf("✅ Подключение к БД успешно! (Хост: %s)\n", dbHost)
	createTables()
}

func createTables() {
	DB.Exec(`CREATE TABLE IF NOT EXISTS users (id SERIAL PRIMARY KEY, email VARCHAR(255) UNIQUE NOT NULL, password_hash VARCHAR(255) NOT NULL);`)
	DB.Exec(`CREATE TABLE IF NOT EXISTS orders (id SERIAL PRIMARY KEY, user_id INT NOT NULL REFERENCES users(id), side VARCHAR(10), type VARCHAR(10) DEFAULT 'limit', price NUMERIC, amount NUMERIC, timestamp BIGINT, status VARCHAR(20) DEFAULT 'OPEN', remaining_amount NUMERIC);`)
	DB.Exec(`CREATE TABLE IF NOT EXISTS accounts (id SERIAL PRIMARY KEY, user_id INT NOT NULL REFERENCES users(id), currency VARCHAR(10) NOT NULL, balance NUMERIC(20, 8) DEFAULT 0, UNIQUE(user_id, currency));`)
	DB.Exec(`CREATE TABLE IF NOT EXISTS trades (id SERIAL PRIMARY KEY, buyer_id INT REFERENCES users(id), seller_id INT REFERENCES users(id), amount NUMERIC, price NUMERIC, timestamp BIGINT DEFAULT extract(epoch from now()));`)

	// Миграции (добавление колонок, если их нет)
	DB.Exec(`ALTER TABLE accounts ALTER COLUMN balance TYPE NUMERIC(20, 8)`)
	DB.Exec(`ALTER TABLE orders ADD COLUMN IF NOT EXISTS status VARCHAR(20) DEFAULT 'OPEN'`)
	DB.Exec(`ALTER TABLE orders ADD COLUMN IF NOT EXISTS remaining_amount NUMERIC`)
	DB.Exec(`ALTER TABLE orders ADD COLUMN IF NOT EXISTS stop_price NUMERIC DEFAULT 0`) // <--- Добавляем колонку стоп-цены
}

// --- СТРУКТУРЫ ДАННЫХ ---

type DBOrder struct {
	ID        int     `json:"id"`
	UserID    int     `json:"user_id"`
	Side      string  `json:"side"`
	Price     float64 `json:"price"`
	Amount    float64 `json:"amount"`
	Remaining float64 `json:"remaining"`
	Type      string  `json:"type"`
	Timestamp int64   `json:"timestamp"`
	StopPrice float64 `json:"stop_price"` // <--- НОВОЕ ПОЛЕ
}

type Candle struct {
	Time   string  `json:"time"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume"`
}

// --- ФУНКЦИИ ОРДЕРОВ ---

// SaveOrder — теперь принимает и сохраняет stopPrice
func SaveOrder(userID int, side, orderType string, price, amount, stopPrice float64, timestamp int64) (int, error) {
	var id int
	query := `INSERT INTO orders (user_id, side, type, price, amount, remaining_amount, stop_price, timestamp, status) 
              VALUES ($1, $2, $3, $4, $5, $5, $6, $7, 'OPEN') RETURNING id`

	err := DB.QueryRow(query, userID, side, orderType, price, amount, stopPrice, timestamp).Scan(&id)
	return id, err
}

// LoadAllOpenOrders — восстанавливает все активные ордера, включая стопы
func LoadAllOpenOrders() ([]DBOrder, error) {
	query := `
        SELECT id, user_id, side, type, price, amount, remaining_amount, stop_price, timestamp 
        FROM orders 
        WHERE status = 'OPEN' AND remaining_amount > 0 
        ORDER BY id ASC
    `
	rows, err := DB.Query(query)
	if err != nil { return nil, err }
	defer rows.Close()

	var orders []DBOrder
	for rows.Next() {
		var o DBOrder
		if err := rows.Scan(&o.ID, &o.UserID, &o.Side, &o.Type, &o.Price, &o.Amount, &o.Remaining, &o.StopPrice, &o.Timestamp); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, nil
}

func CancelOrderDB(orderID int) error {
	_, err := DB.Exec("UPDATE orders SET status = 'CANCELLED' WHERE id = $1", orderID)
	return err
}

func UpdateOrder(orderID int, filledAmount float64) error {
	query := `UPDATE orders SET remaining_amount = remaining_amount - $2, 
              status = CASE WHEN (remaining_amount - $2) <= 0.00000001 THEN 'FILLED' ELSE 'OPEN' END WHERE id = $1`
	_, err := DB.Exec(query, orderID, filledAmount)
	return err
}

// --- ГРАФИК ---

func GetCandles() ([]Candle, error) {
	query := `SELECT to_char(date_trunc('minute', to_timestamp(timestamp)), 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), 
              (array_agg(price ORDER BY timestamp ASC))[1], MAX(price), MIN(price), (array_agg(price ORDER BY timestamp DESC))[1], SUM(amount)
              FROM trades GROUP BY 1 ORDER BY 1 ASC LIMIT 100;`
	rows, err := DB.Query(query)
	if err != nil { return nil, err }
	defer rows.Close()
	var candles []Candle
	for rows.Next() {
		var c Candle
		rows.Scan(&c.Time, &c.Open, &c.High, &c.Low, &c.Close, &c.Volume)
		candles = append(candles, c)
	}
	if len(candles) == 0 {
		candles = append(candles, Candle{Time: time.Now().Format(time.RFC3339), Open: 0, High: 0, Low: 0, Close: 0, Volume: 0})
	}
	return candles, nil
}

// --- ПОЛЬЗОВАТЕЛИ ---

func GetUserByEmail(email string) (int, string, error) {
	var id int; var pass string
	err := DB.QueryRow("SELECT id, password_hash FROM users WHERE email = $1", email).Scan(&id, &pass)
	return id, pass, err
}

func CreateUser(email, pass string) error {
	_, err := DB.Exec("INSERT INTO users (email, password_hash) VALUES ($1, $2)", email, pass)
	return err
}

// GetOpenOrders — для личного кабинета пользователя
func GetOpenOrders(userID int) ([]DBOrder, error) {
	rows, err := DB.Query(`SELECT id, side, price, amount, remaining_amount, type, timestamp, stop_price FROM orders WHERE user_id = $1 AND status = 'OPEN'`, userID)
	if err != nil { return nil, err }
	defer rows.Close()
	var orders []DBOrder
	for rows.Next() {
		var o DBOrder
		o.UserID = userID
		rows.Scan(&o.ID, &o.Side, &o.Price, &o.Amount, &o.Remaining, &o.Type, &o.Timestamp, &o.StopPrice)
		orders = append(orders, o)
	}
	return orders, nil
}