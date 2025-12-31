package storage

import (
	"database/sql"
	"log"
)

// GetBalance возвращает текущий баланс пользователя в конкретной валюте
func GetBalance(userID int, currency string) (float64, error) {
	var balance float64
	err := DB.QueryRow("SELECT balance FROM accounts WHERE user_id = $1 AND currency = $2", userID, currency).Scan(&balance)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	return balance, nil
}

// AddBalance пополняет баланс или создает запись, если её еще нет (UPSERT)
func AddBalance(userID int, currency string, amount float64) error {
	query := `INSERT INTO accounts (user_id, currency, balance) VALUES ($1, $2, $3)
              ON CONFLICT (user_id, currency) DO UPDATE SET balance = accounts.balance + EXCLUDED.balance`
	_, err := DB.Exec(query, userID, currency, amount)
	return err
}

// Withdraw безопасно списывает средства, проверяя наличие достаточной суммы прямо в SQL-запросе
func Withdraw(userID int, currency string, amount float64) error {
	// Используем условие balance >= $3, чтобы избежать "овердрафта" на уровне БД
	query := `
		UPDATE accounts 
		SET balance = balance - $3 
		WHERE user_id = $1 AND currency = $2 AND balance >= $3
	`
	res, err := DB.Exec(query, userID, currency, amount)
	if err != nil {
		return err
	}

	// Проверяем, была ли обновлена хоть одна строка. 
	// Если rows == 0, значит условие balance >= amount не выполнилось (недостаточно средств)
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return sql.ErrNoRows // Трактуем отсутствие обновлений как ошибку нехватки средств
	}

	return nil
}

// ProcessTrade завершает сделку, начисляя активы сторонам (списание произошло заранее при создании ордера)
func ProcessTrade(buyerID, sellerID int, amount, price float64) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	totalUSD := amount * price
	feeRate := 0.001 // Комиссия 0.1%

	// --- 1. ПРОДАВЕЦ ---
	// BTC у него уже списали в server.go через функцию Withdraw при создании ордера.
	// Начисляем ему полученные USD за вычетом комиссии.
	usdToSeller := totalUSD * (1 - feeRate)
	_, err = tx.Exec(`UPDATE accounts SET balance = balance + $1 WHERE user_id = $2 AND currency = 'USD'`, usdToSeller, sellerID)
	if err != nil {
		log.Printf("Trade Error (Seller USD): %v", err)
		return err
	}

	// --- 2. ПОКУПАТЕЛЬ ---
	// USD у него уже списали в server.go через функцию Withdraw при создании ордера.
	// Начисляем ему купленные BTC за вычетом комиссии.
	btcToBuyer := amount * (1 - feeRate)
	_, err = tx.Exec(`UPDATE accounts SET balance = balance + $1 WHERE user_id = $2 AND currency = 'BTC'`, btcToBuyer, buyerID)
	if err != nil {
		log.Printf("Trade Error (Buyer BTC): %v", err)
		return err
	}

	// --- 3. ЛОГИРОВАНИЕ СДЕЛКИ ---
	_, err = tx.Exec(`INSERT INTO trades (buyer_id, seller_id, amount, price) VALUES ($1, $2, $3, $4)`, buyerID, sellerID, amount, price)
	if err != nil {
		log.Printf("Trade Error (Log Trade): %v", err)
		return err
	}

	return tx.Commit()
}