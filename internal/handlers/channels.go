package handlers

import (
	"fmt"
	"log"
	"net/http"

	"ad_market/internal/database"
	"ad_market/internal/middleware"
)

type ChannelsHandler struct{}

func NewChannelsHandler() *ChannelsHandler {
	return &ChannelsHandler{}
}

// GetMyChannels обрабатывает GET запрос для получения каналов пользователя
func (h *ChannelsHandler) GetMyChannels(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodGet) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	log.Printf("📺 Запрос моих каналов для кошелька: %s", walletAddress)

	// Получаем каналы из базы данных
	channels, err := database.GetMyChannels(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка при получении каналов: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get channels: %v", err))
		return
	}

	// Отправляем ответ
	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"channels": channels,
		"count":    len(channels),
	})
}

// GetExternalChannels обрабатывает GET запрос для получения внешних каналов
func (h *ChannelsHandler) GetExternalChannels(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodGet) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	log.Printf("📺 Запрос внешних каналов для кошелька: %s", walletAddress)

	// Получаем каналы из базы данных
	channels, err := database.GetExternalChannels(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка при получении внешних каналов: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get external channels: %v", err))
		return
	}

	// Отправляем ответ
	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"channels": channels,
		"count":    len(channels),
	})
}

// HandleOptions обрабатывает OPTIONS запросы для CORS
func (h *ChannelsHandler) HandleOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.WriteHeader(http.StatusOK)
}
