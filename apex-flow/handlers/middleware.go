package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// AuthMiddleware — это наш "Охранник"
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. Получаем заголовок Authorization
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Требуется авторизация (нет токена)"})
			return
		}

		// 2. Формат обычно такой: "Bearer <token>". Нам нужно убрать слово "Bearer "
		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		if tokenString == authHeader {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Неверный формат токена (нужен Bearer)"})
			return
		}

		// 3. Проверяем токен
		claims := jwt.MapClaims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return JwtKey, nil // Используем наш общий ключ
		})

		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Токен недействителен"})
			return
		}

		// 4. Если всё ок — достаем ID пользователя из токена
		userID := claims["sub"].(float64) // JWT хранит числа как float
		
		// Записываем ID пользователя в контекст запроса, чтобы placeOrder мог его использовать
		c.Set("userID", int(userID))

		// Пропускаем запрос дальше
		c.Next()
	}
}