package handlers

import (
	"apex-flow/storage"
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// Секретный ключ, которым подписываются токены. 
// В продакшене это должно быть в переменных окружения (ENV), но пока так.
var JwtKey = []byte("my_secret_key_apex_flow")

// Структура для приема данных (Login и Register одинаковые по полям)
type AuthRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// --- РЕГИСТРАЦИЯ ---
func Register(c *gin.Context) {
	var req AuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных"})
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), 14)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка хеширования"})
		return
	}

	err = storage.CreateUser(req.Email, string(hashedPassword))
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Пользователь уже существует"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Регистрация успешна!"})
}

// --- ВХОД (LOGIN) ---
func Login(c *gin.Context) {
	var req AuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных"})
		return
	}

	// 1. Ищем пользователя в БД
	var dbPassword string
	var userID int
	
	// Делаем запрос в базу: "Дай мне ID и Пароль того, у кого такой email"
	err := storage.DB.QueryRow("SELECT id, password_hash FROM users WHERE email=$1", req.Email).Scan(&userID, &dbPassword)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Пользователь не найден"})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка БД"})
		return
	}

	// 2. Сравниваем пароли (Введенный vs Хеш из БД)
	err = bcrypt.CompareHashAndPassword([]byte(dbPassword), []byte(req.Password))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Неверный пароль"})
		return
	}

	// 3. Генерируем JWT Токен
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": userID,                            // ID пользователя (Subject)
		"exp": time.Now().Add(time.Hour * 24).Unix(), // Срок годности - 24 часа
	})

	tokenString, err := token.SignedString(JwtKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось создать токен"})
		return
	}

	// 4. Отдаем токен пользователю
	c.JSON(http.StatusOK, gin.H{
		"token": tokenString,
		"message": "Успешный вход",
	})
}