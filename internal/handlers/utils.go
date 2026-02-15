package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"strconv"
	"strings"
)

// JSONResponse отправляет JSON ответ с указанным статус-кодом
func JSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(statusCode)
	
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("❌ Ошибка кодирования JSON ответа: %v", err)
	}
}

// ErrorResponse отправляет JSON ответ с ошибкой
func ErrorResponse(w http.ResponseWriter, statusCode int, message string) {
	JSONResponse(w, statusCode, map[string]interface{}{
		"success": false,
		"error":   message,
	})
}

// SuccessResponse отправляет JSON ответ об успешной операции
func SuccessResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	if data == nil {
		JSONResponse(w, statusCode, map[string]interface{}{
			"success": true,
		})
		return
	}
	
	// Проверяем, является ли data структурой с полем Success через рефлексию
	dataType := reflect.TypeOf(data)
	if dataType != nil && dataType.Kind() == reflect.Struct {
		// Проверяем наличие поля Success в структуре
		if _, found := dataType.FieldByName("Success"); found {
			// Если поле Success есть, используем data напрямую (структура сама содержит success)
			JSONResponse(w, statusCode, data)
			return
		}
	}
	
	// Проверяем, является ли data map с полем success
	if dataMap, ok := data.(map[string]interface{}); ok {
		if _, hasSuccess := dataMap["success"]; hasSuccess {
			JSONResponse(w, statusCode, data)
			return
		}
	}
	
	// Иначе оборачиваем в стандартный формат
	JSONResponse(w, statusCode, map[string]interface{}{
		"success": true,
		"data":    data,
	})
}

// HandleMethodNotAllowed проверяет метод запроса и возвращает ошибку если метод не разрешен
func HandleMethodNotAllowed(w http.ResponseWriter, r *http.Request, allowedMethods ...string) bool {
	for _, method := range allowedMethods {
		if r.Method == method {
			return false
		}
	}
	
	ErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
	return true
}

// HandleCORS обрабатывает preflight OPTIONS запросы
func HandleCORS(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return true
	}
	return false
}

// extractWalletAndPostID извлекает адрес кошелька и ID поста из URL пути
func extractWalletAndPostID(path, prefix string) (string, int64, error) {
	path = strings.TrimPrefix(path, prefix)
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return "", 0, fmt.Errorf("Wallet address and post ID are required")
	}

	walletAddress := strings.TrimSpace(parts[0])
	postIDStr := strings.TrimSpace(parts[1])

	postID, err := strconv.ParseInt(postIDStr, 10, 64)
	if err != nil {
		return "", 0, fmt.Errorf("Invalid post ID")
	}

	return walletAddress, postID, nil
}
