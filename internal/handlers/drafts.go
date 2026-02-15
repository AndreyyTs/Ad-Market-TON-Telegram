package handlers

import (
	"fmt"
	"log"
	"net/http"

	"ad_market/internal/database"
	"ad_market/internal/middleware"
)

type DraftsHandler struct{}

func NewDraftsHandler() *DraftsHandler {
	return &DraftsHandler{}
}

// GetDraftsByWallet обрабатывает GET запрос для получения черновиков по адресу кошелька из токена
func (h *DraftsHandler) GetDraftsByWallet(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodGet) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		log.Printf("❌ Адрес кошелька не найден в заголовке X-Wallet-Address")
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	log.Printf("📋 Запрос черновиков для кошелька: %s", walletAddress)
	log.Printf("🔍 Проверяем наличие связей в user_wallets для адреса: %s", walletAddress)

	// Получаем черновики из базы данных
	drafts, err := database.GetDraftsByWalletAddress(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка при получении черновиков: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get drafts: %v", err))
		return
	}

	// Отправляем ответ
	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"drafts": drafts,
		"count":  len(drafts),
	})
}

// HandleOptions обрабатывает OPTIONS запросы для CORS
func (h *DraftsHandler) HandleOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.WriteHeader(http.StatusOK)
}
