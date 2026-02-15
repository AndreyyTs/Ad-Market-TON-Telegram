package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"ad_market/internal/database"
	"ad_market/internal/middleware"
	"ad_market/internal/models"
)

type PostsHandler struct {
	bot interface {
		SendPostDraftToChannelOwner(postID int64, channelID string) error
		DeletePost(postID int64) error
	}
}

func NewPostsHandler(bot interface {
	SendPostDraftToChannelOwner(postID int64, channelID string) error
	DeletePost(postID int64) error
}) *PostsHandler {
	return &PostsHandler{bot: bot}
}

// CreatePost обрабатывает POST запрос для создания поста из черновика
func (h *PostsHandler) CreatePost(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Парсим тело запроса
	var req models.CreatePostRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("❌ Ошибка парсинга запроса: %v", err)
		ErrorResponse(w, http.StatusBadRequest, fmt.Sprintf("Invalid request body: %v", err))
		return
	}

	// Валидация
	if req.DraftID == 0 {
		ErrorResponse(w, http.StatusBadRequest, "draft_id is required")
		return
	}
	if req.ChannelID == "" {
		ErrorResponse(w, http.StatusBadRequest, "channel_id is required")
		return
	}
	if req.PriceTon <= 0 {
		ErrorResponse(w, http.StatusBadRequest, "price_ton must be greater than 0")
		return
	}

	log.Printf("📝 Создание поста из черновика ID=%d для кошелька %s", req.DraftID, walletAddress)

	// Создаем пост
	post, err := database.CreatePostFromDraft(walletAddress, req)
	if err != nil {
		log.Printf("❌ Ошибка при создании поста: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to create post: %v", err))
		return
	}

	SuccessResponse(w, http.StatusCreated, post)
}

// GetMyPosts обрабатывает GET запрос для получения постов пользователя
func (h *PostsHandler) GetMyPosts(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodGet) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Парсим query параметры для фильтров
	filters := models.PostFilters{
		Role:              r.URL.Query().Get("role"),
		Status:            r.URL.Query().Get("status"),
		DateFrom:          r.URL.Query().Get("date_from"),
		DateTo:            r.URL.Query().Get("date_to"),
		SortBy:            r.URL.Query().Get("sort_by"),
		SortOrder:         r.URL.Query().Get("sort_order"),
		AdvertiserUsername: r.URL.Query().Get("advertiser_username"),
		ChannelID:         r.URL.Query().Get("channel_id"),
	}

	// Устанавливаем значения по умолчанию
	if filters.Role == "" {
		filters.Role = "all"
	}
	if filters.Status == "" {
		filters.Status = "all"
	}
	if filters.SortBy == "" {
		filters.SortBy = "created_at"
	}
	if filters.SortOrder == "" {
		filters.SortOrder = "desc"
	}
	if filters.AdvertiserUsername == "" {
		filters.AdvertiserUsername = "all"
	}
	if filters.ChannelID == "" {
		filters.ChannelID = "all"
	}

	log.Printf("📝 Запрос постов для кошелька: %s с фильтрами: %+v", walletAddress, filters)

	// Получаем посты из базы данных
	posts, err := database.GetMyPosts(walletAddress, filters)
	if err != nil {
		log.Printf("❌ Ошибка при получении постов: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get posts: %v", err))
		return
	}

	// Отправляем ответ
	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"posts": posts,
		"count": len(posts),
	})
}

// CancelPost обрабатывает POST запрос для отмены поста
func (h *PostsHandler) CancelPost(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем ID поста из пути
	path := strings.TrimPrefix(r.URL.Path, "/posts/cancel/")
	if path == "" {
		ErrorResponse(w, http.StatusBadRequest, "Post ID is required")
		return
	}

	postIDStr := strings.TrimSpace(path)

	var postID int64
	if _, err := fmt.Sscanf(postIDStr, "%d", &postID); err != nil {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	log.Printf("❌ Отмена поста ID=%d для кошелька %s", postID, walletAddress)

	// Отменяем пост
	err := database.CancelPost(walletAddress, postID)
	if err != nil {
		// Проверяем, нужно ли удалить пост из канала
		var needsDeletion *database.PostNeedsDeletion
		if errors.As(err, &needsDeletion) {
			// Пост был опубликован, удаляем его из канала
			log.Printf("📤 Пост %d был опубликован, удаляем из канала", needsDeletion.PostID)
			if h.bot != nil {
				deleteErr := h.bot.DeletePost(needsDeletion.PostID)
				if deleteErr != nil {
					log.Printf("❌ Ошибка при удалении поста %d из канала: %v", needsDeletion.PostID, deleteErr)
					// Не возвращаем ошибку, так как статус уже обновлен
					// Пост будет удален джобой позже
				} else {
					log.Printf("✅ Пост %d успешно удален из канала", needsDeletion.PostID)
				}
			}
		} else {
			// Проверяем, является ли ошибка связанной с инцидентом
			errMsg := err.Error()
			if strings.Contains(errMsg, "инцидент") || strings.Contains(errMsg, "модератор") {
				log.Printf("⚠️ Попытка отменить пост %d со статусом 'инцидент'", postID)
				ErrorResponse(w, http.StatusForbidden, errMsg)
				return
			}
			log.Printf("❌ Ошибка при отмене поста: %v", err)
			ErrorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Пост успешно отменен",
	})
}

// ApprovePost обрабатывает POST запрос для одобрения поста
func (h *PostsHandler) ApprovePost(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем ID поста из пути
	path := strings.TrimPrefix(r.URL.Path, "/posts/approve/")
	if path == "" {
		ErrorResponse(w, http.StatusBadRequest, "Post ID is required")
		return
	}

	postIDStr := strings.TrimSpace(path)
	var postID int64
	if _, err := fmt.Sscanf(postIDStr, "%d", &postID); err != nil {
		ErrorResponse(w, http.StatusBadRequest, "Invalid post ID")
		return
	}

	log.Printf("✅ Одобрение поста ID=%d для кошелька %s", postID, walletAddress)

	// Одобряем пост
	err := database.ApprovePost(walletAddress, postID)
	if err != nil {
		log.Printf("❌ Ошибка при одобрении поста: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to approve post: %v", err))
		return
	}

	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Пост успешно одобрен",
	})
}

// PayPost обрабатывает POST запрос для оплаты поста
// Теперь генерирует URL для деплоя смарт-контракта вместо простого обновления статуса
func (h *PostsHandler) PayPost(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем ID поста из пути
	path := strings.TrimPrefix(r.URL.Path, "/posts/pay/")
	if path == "" {
		ErrorResponse(w, http.StatusBadRequest, "Post ID is required")
		return
	}

	postIDStr := strings.TrimSpace(path)
	var postID int64
	if _, err := fmt.Sscanf(postIDStr, "%d", &postID); err != nil {
		ErrorResponse(w, http.StatusBadRequest, "Invalid post ID")
		return
	}

	log.Printf("💰 Генерация URL деплоя для оплаты поста ID=%d для кошелька %s", postID, walletAddress)

	// Проверяем, что пост в статусе "согласован владельцем канала"
	var currentContractStatus string
	err := database.DB.QueryRow(`
		SELECT contract_status
		FROM ads.posts
		WHERE id = $1
	`, postID).Scan(&currentContractStatus)

	if err != nil {
		log.Printf("❌ Ошибка при получении статуса поста: %v", err)
		http.Error(w, fmt.Sprintf("Failed to get post status: %v", err), http.StatusInternalServerError)
		return
	}

	if currentContractStatus != "согласован владельцем канала" {
		http.Error(w, fmt.Sprintf("Post must be 'согласован владельцем канала' to pay, current status: %s", currentContractStatus), http.StatusBadRequest)
		return
	}

	// Проверяем, что пользователь является рекламодателем
	var isAdvertiser bool
	err = database.DB.QueryRow(`
		SELECT p.advertiser_id IN (
			SELECT DISTINCT telegram_id 
			FROM ads.user_wallets 
			WHERE wallet_address = $2 AND ban = false
		) as is_advertiser
		FROM ads.posts p
		WHERE p.id = $1
	`, postID, walletAddress).Scan(&isAdvertiser)

	if err != nil {
		log.Printf("❌ Ошибка при проверке прав: %v", err)
		http.Error(w, fmt.Sprintf("Failed to check permissions: %v", err), http.StatusInternalServerError)
		return
	}

	if !isAdvertiser {
		ErrorResponse(w, http.StatusForbidden, "User is not the advertiser for this post")
		return
	}

	// Вызываем генерацию URL деплоя напрямую через ContractsHandler
	contractsHandler := NewContractsHandler()
	result, err := contractsHandler.generateDeployURLInternal(walletAddress, postID)
	if err != nil {
		// Определяем тип ошибки и отправляем соответствующий HTTP статус
		errMsg := err.Error()
		if strings.Contains(errMsg, "not the advertiser") {
			ErrorResponse(w, http.StatusForbidden, errMsg)
		} else if strings.Contains(errMsg, "must be 'согласован владельцем канала'") {
			ErrorResponse(w, http.StatusBadRequest, errMsg)
		} else if strings.Contains(errMsg, "Invalid") || strings.Contains(errMsg, "invalid") {
			ErrorResponse(w, http.StatusBadRequest, errMsg)
		} else {
			ErrorResponse(w, http.StatusInternalServerError, errMsg)
		}
		return
	}

	SuccessResponse(w, http.StatusOK, result)
}

// ConfirmPost обрабатывает POST запрос для согласования поста
func (h *PostsHandler) ConfirmPost(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем ID поста из пути
	path := strings.TrimPrefix(r.URL.Path, "/posts/confirm/")
	if path == "" {
		ErrorResponse(w, http.StatusBadRequest, "Post ID is required")
		return
	}

	postIDStr := strings.TrimSpace(path)
	var postID int64
	if _, err := fmt.Sscanf(postIDStr, "%d", &postID); err != nil {
		ErrorResponse(w, http.StatusBadRequest, "Invalid post ID")
		return
	}

	log.Printf("✅ Согласование поста ID=%d для кошелька %s", postID, walletAddress)

	// Согласовываем пост
	err := database.ConfirmPost(walletAddress, postID)
	if err != nil {
		log.Printf("❌ Ошибка при согласовании поста: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to confirm post: %v", err))
		return
	}

	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Пост успешно согласован",
	})
}

// SendPostDraftToChannelOwner обрабатывает POST запрос для отправки черновика поста владельцу канала
func (h *PostsHandler) SendPostDraftToChannelOwner(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем ID поста из пути
	path := strings.TrimPrefix(r.URL.Path, "/posts/send-draft/")
	if path == "" {
		ErrorResponse(w, http.StatusBadRequest, "Post ID is required")
		return
	}

	postIDStr := strings.TrimSpace(path)
	postID, err := strconv.ParseInt(postIDStr, 10, 64)
	if err != nil {
		ErrorResponse(w, http.StatusBadRequest, "Invalid post ID")
		return
	}

	log.Printf("📤 Запрос на отправку черновика поста ID=%d для кошелька %s", postID, walletAddress)

	// Проверяем, что пользователь является владельцем канала для этого поста
	canSend, err := database.CheckChannelOwnerPermission(walletAddress, postID)
	if err != nil {
		log.Printf("❌ Ошибка при проверке прав: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to check permissions: %v", err))
		return
	}
	if !canSend {
		ErrorResponse(w, http.StatusForbidden, "User is not the owner of the channel for this post")
		return
	}

	// Получаем channel_id поста
	channelID, err := database.GetPostChannelID(postID)
	if err != nil {
		log.Printf("❌ Ошибка при получении channel_id: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get channel ID: %v", err))
		return
	}

	// Отправляем черновик поста владельцам канала через бота
	if h.bot != nil {
		err = h.bot.SendPostDraftToChannelOwner(postID, channelID)
		if err != nil {
			log.Printf("❌ Ошибка при отправке черновика поста: %v", err)
			http.Error(w, fmt.Sprintf("Failed to send post draft: %v", err), http.StatusInternalServerError)
			return
		}
		} else {
			ErrorResponse(w, http.StatusServiceUnavailable, "Bot is not available")
			return
		}

	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Черновик поста успешно отправлен владельцам канала",
	})
}

// HandleOptions обрабатывает OPTIONS запросы для CORS
func (h *PostsHandler) HandleOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.WriteHeader(http.StatusOK)
}
