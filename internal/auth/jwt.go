package auth

import (
	"errors"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// jwtSecret хранит секретный ключ для подписи JWT токенов
var jwtSecret []byte

// init инициализирует секретный ключ из переменной окружения
func init() {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		// В production обязательно использовать переменную окружения
		secret = "default-secret-key-change-in-production-98123481470140082190839012"
	}
	jwtSecret = []byte(secret)
}

// Claims представляет структуру данных JWT токена
type Claims struct {
	WalletAddress        string `json:"wallet_address"` // Адрес кошелька TON
	jwt.RegisteredClaims        // Стандартные поля JWT (exp, iat и т.д.)
}

// GenerateToken создает новый JWT токен для указанного адреса кошелька
// Токен действителен до 2 часов и содержит адрес кошелька в поле wallet_address
func GenerateToken(walletAddress string) (string, error) {
	if walletAddress == "" {
		return "", errors.New("wallet address is required")
	}

	expirationTime := time.Now().Add(2 * time.Hour)

	claims := &Claims{
		WalletAddress: walletAddress, // Адрес кошелька будет в токене
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jwtSecret)
	if err != nil {
		return "", err
	}

	return tokenString, nil
}

// ValidateToken проверяет валидность JWT токена и возвращает claims
// Возвращает ошибку, если токен невалиден, истек или имеет неверную подпись
func ValidateToken(tokenString string) (*Claims, error) {
	claims := &Claims{}

	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return jwtSecret, nil
	})

	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, errors.New("invalid token")
	}

	return claims, nil
}
