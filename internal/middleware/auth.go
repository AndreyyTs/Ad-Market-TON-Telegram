package middleware

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"ad_market/internal/auth"
)

// Authenticate проверяет JWT токен из заголовка Authorization
// Если токен валиден, добавляет wallet_address в заголовок X-Wallet-Address
func Authenticate(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, err := extractAndValidateToken(r)
		if err != nil {
			log.Printf("❌ Ошибка аутентификации: %v", err)
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		if claims.WalletAddress == "" {
			log.Printf("❌ Адрес кошелька пустой в токене")
			http.Error(w, "Wallet address not found in token", http.StatusUnauthorized)
			return
		}
		log.Printf("✅ Аутентификация успешна, адрес кошелька: %s", claims.WalletAddress)
		r.Header.Set("X-Wallet-Address", claims.WalletAddress)
		next(w, r)
	}
}

// GetWalletAddressFromRequest извлекает адрес кошелька из заголовка X-Wallet-Address
// Заголовок устанавливается AuthMiddleware после успешной валидации JWT токена
func GetWalletAddressFromRequest(r *http.Request) string {
	return r.Header.Get("X-Wallet-Address")
}

// extractAndValidateToken извлекает токен из заголовка и валидирует его
func extractAndValidateToken(r *http.Request) (*auth.Claims, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return nil, fmt.Errorf("Authorization header is required")
	}

	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || parts[0] != "Bearer" {
		return nil, fmt.Errorf("Invalid authorization header format. Expected: Bearer <token>")
	}

	claims, err := auth.ValidateToken(parts[1])
	if err != nil {
		log.Printf("❌ Ошибка валидации токена: %v", err)
		return nil, fmt.Errorf("Invalid or expired token: %v", err)
	}

	return claims, nil
}
