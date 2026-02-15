package middleware

import (
	"net/http"
	"os"
)

var corsAllowOrigin string

func init() {
	corsAllowOrigin = os.Getenv("CORS_ALLOW_ORIGIN")
	if corsAllowOrigin == "" {
		corsAllowOrigin = "https://adton.ru/"
	}
}

// CORSMiddleware добавляет CORS заголовки ко всем HTTP запросам
// Позволяет фронтенду делать запросы с любого домена (*)
// Автоматически обрабатывает preflight (OPTIONS) запросы
func CORSMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Устанавливаем CORS заголовки для разрешения кросс-доменных запросов
		w.Header().Set("Access-Control-Allow-Origin", corsAllowOrigin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		// Обрабатываем preflight запросы (браузер проверяет разрешения перед реальным запросом)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Вызываем следующий обработчик в цепочке
		next(w, r)
	}
}
