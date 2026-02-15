package handlers

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"ad_market/internal/auth"
	"ad_market/internal/middleware"
	"ad_market/internal/ton"
	tonutils "ad_market/internal/ton"

	"github.com/xssnick/tonutils-go/address"
)

type AuthHandler struct {
	db *sql.DB
}

func NewAuthHandler(db *sql.DB) *AuthHandler {
	return &AuthHandler{
		db: db,
	}
}

// VerifyWalletRequest запрос на верификацию кошелька
// MVP: ton_proof пока не используется, просто принимаем адрес
type VerifyWalletRequest struct {
	Address string `json:"address"`
}

// VerifyWalletResponse ответ с токеном
type VerifyWalletResponse struct {
	Success       bool   `json:"success"`
	Token         string `json:"token,omitempty"`
	WalletAddress string `json:"wallet_address,omitempty"`
	SecretKey     string `json:"secret_key,omitempty"`
	Message       string `json:"message"`
}

// VerifyWallet проверяет кошелек и выдает JWT токен
// MVP: ton_proof пока не используется, просто принимаем адрес
// POST /api/auth/verify
func (h *AuthHandler) VerifyWallet(w http.ResponseWriter, r *http.Request) {
	if HandleCORS(w, r) {
		return
	}

	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	var req VerifyWalletRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("❌ Ошибка декодирования запроса: %v", err)
		ErrorResponse(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}

	if req.Address == "" {
		log.Printf("⚠️ Запрос верификации без адреса")
		ErrorResponse(w, http.StatusBadRequest, "address is required")
		return
	}

	log.Printf("📥 Получен запрос верификации: Address=%s", req.Address)

	// Парсим адрес используя tonutils-go
	// Если адрес в raw формате (0:hash), конвертируем в user-friendly
	var addr *address.Address
	var err error
	if strings.Contains(req.Address, ":") {
		// Raw формат: workchain:hash_hex
		addr, err = parseRawAddress(req.Address)
		if err != nil {
			log.Printf("❌ Ошибка парсинга raw адреса кошелька: %v", err)
			ErrorResponse(w, http.StatusBadRequest, "Invalid wallet address format: "+err.Error())
			return
		}
	} else {
		// User-friendly формат
		addr, err = address.ParseAddr(req.Address)
		if err != nil {
			log.Printf("❌ Ошибка парсинга адреса кошелька: %v", err)
			ErrorResponse(w, http.StatusBadRequest, "Invalid wallet address format: "+err.Error())
			return
		}
	}
	
	// Нормализуем адрес в testnet формат (bounceable, начинается с kQ)
	// Всегда используем testnet формат для JWT токена
	normalizedAddress := addr.Bounce(true).Testnet(true).String()
	
	log.Printf("✅ Подключен кошелек: %s (normalized testnet: %s)", req.Address, normalizedAddress)

	// Проверяем, что кошелек существует в базе данных, если нет - создаем
	var exists bool
	checkQuery := `SELECT EXISTS(SELECT 1 FROM ads.wallets WHERE wallet_address = $1)`
	err = h.db.QueryRow(checkQuery, normalizedAddress).Scan(&exists)
	if err != nil {
		log.Printf("❌ Ошибка проверки кошелька в БД: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, "Database error: "+err.Error())
		return
	}

	if !exists {
		// Определяем тип сети кошелька
		walletType := detectWalletType(normalizedAddress)

		// Генерируем secret_key (UUID)
		secretKey := generateUUID()

		// Создаем новый кошелек
		insertQuery := `
			INSERT INTO ads.wallets (wallet_address, wallet_type, secret_key)
			VALUES ($1, $2, $3)
			ON CONFLICT (wallet_address) DO NOTHING
		`
		_, err = h.db.Exec(insertQuery, normalizedAddress, walletType, secretKey)
		if err != nil {
			log.Printf("❌ Ошибка создания кошелька в БД: %v", err)
			ErrorResponse(w, http.StatusInternalServerError, "Database error: "+err.Error())
			return
		}
		log.Printf("✅ Создан новый кошелек: %s (тип: %s)", normalizedAddress, walletType)
	}

	// Генерируем JWT токен с адресом кошелька
	log.Printf("🔑 Генерируем JWT токен для кошелька: %s", normalizedAddress)
	token, err := auth.GenerateToken(normalizedAddress)
	if err != nil {
		log.Printf("❌ Ошибка генерации токена: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, "Failed to generate token: "+err.Error())
		return
	}
	log.Printf("✅ JWT токен успешно создан для кошелька: %s", normalizedAddress)

	// Получаем secret_key для кошелька
	var secretKey string
	secretQuery := `SELECT secret_key FROM ads.wallets WHERE wallet_address = $1`
	err = h.db.QueryRow(secretQuery, normalizedAddress).Scan(&secretKey)
	if err != nil {
		log.Printf("❌ Ошибка получения secret_key: %v", err)
		// Продолжаем без secret_key, но логируем ошибку
		secretKey = ""
	}

	// Отправляем ответ напрямую, так как структура уже содержит поле success
	JSONResponse(w, http.StatusOK, VerifyWalletResponse{
		Success:       true,
		Token:         token,
		WalletAddress: normalizedAddress,
		SecretKey:     secretKey,
		Message:       "Wallet verified successfully",
	})
}

// GeneratePayload генерирует payload (nonce) для ton_proof запроса
// Payload используется для предотвращения replay атак
// GET /api/auth/payload
func (h *AuthHandler) GeneratePayload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Генерируем payload
	payload, err := ton.GeneratePayload()
	if err != nil {
		log.Printf("❌ Ошибка генерации payload: %v", err)
		http.Error(w, "Failed to generate payload: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"payload": payload,
	})
}

// normalizeWalletAddress нормализует адрес кошелька в testnet формат (bounceable, начинается с kQ)
func normalizeWalletAddress(addrStr string) (string, error) {
	if len(addrStr) == 0 {
		return "", fmt.Errorf("empty address")
	}

	// Парсим адрес используя tonutils-go
	addr, err := address.ParseAddr(addrStr)
	if err != nil {
		return "", fmt.Errorf("failed to parse address: %w", err)
	}

	// Нормализуем адрес в testnet формат (bounceable, начинается с kQ)
	// Всегда используем testnet формат для единообразия
	return addr.Bounce(true).Testnet(true).String(), nil
}

// detectWalletType определяет тип сети кошелька по формату адреса
func detectWalletType(addrStr string) string {
	if len(addrStr) == 0 {
		return "Mainnet" // по умолчанию
	}

	// Используем функцию IsTestnet для правильного определения сети
	if tonutils.IsTestnet(addrStr) {
		return "Testnet"
	}

	// Используем функцию IsTestnet для определения сети
	if tonutils.IsTestnet(addrStr) {
		return "Testnet"
	}
	return "Mainnet"
}

// generateUUID генерирует простой UUID-подобный идентификатор
func generateUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b[:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" + hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:])
}

// parseRawAddress парсит адрес в raw формате (workchain:hash_hex)
func parseRawAddress(rawAddr string) (*address.Address, error) {
	parts := strings.Split(rawAddr, ":")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid raw address format: expected workchain:hash")
	}

	// Парсим workchain
	workchain, err := strconv.ParseInt(parts[0], 10, 32)
	if err != nil {
		return nil, fmt.Errorf("invalid workchain: %w", err)
	}

	// Декодируем hash из hex
	hash, err := hex.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid hash hex: %w", err)
	}
	if len(hash) != 32 {
		return nil, fmt.Errorf("invalid hash length: expected 32 bytes, got %d", len(hash))
	}

	// Всегда создаем адрес с testnet флагами (0x51 = bounceable testnet)
	// Потом адрес будет конвертирован в нужный формат через .Bounce().Testnet()
	flags := byte(0x51) // bounceable testnet

	// Создаем адрес
	addr := address.NewAddress(flags, byte(workchain), hash)
	return addr, nil
}

// GetSecretKey возвращает secret_key для кошелька
// GET /api/auth/secret?wallet_address=...
func (h *AuthHandler) GetSecretKey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	walletAddress := r.URL.Query().Get("wallet_address")
	if walletAddress == "" {
		http.Error(w, "wallet_address is required", http.StatusBadRequest)
		return
	}

	// Нормализуем адрес
	normalizedAddress, err := normalizeWalletAddress(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка нормализации адреса: %v", err)
		http.Error(w, "Invalid wallet address format: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Получаем secret_key
	var secretKey string
	query := `SELECT secret_key FROM ads.wallets WHERE wallet_address = $1`
	err = h.db.QueryRow(query, normalizedAddress).Scan(&secretKey)
	if err != nil {
		log.Printf("❌ Ошибка получения secret_key: %v", err)
		http.Error(w, "Wallet not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":        true,
		"wallet_address": normalizedAddress,
		"secret_key":     secretKey,
	})
}

// WalletUser представляет привязанного пользователя к кошельку
type WalletUser struct {
	TelegramID int64  `json:"telegram_id"`
	Username   string `json:"username"`
}

// GetWalletUsers возвращает список пользователей, привязанных к кошельку
// GET /api/wallet/users (адрес из токена)
func (h *AuthHandler) GetWalletUsers(w http.ResponseWriter, r *http.Request) {
	if HandleCORS(w, r) {
		return
	}

	if HandleMethodNotAllowed(w, r, http.MethodGet) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Нормализуем адрес
	normalizedAddress, err := normalizeWalletAddress(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка нормализации адреса: %v", err)
		ErrorResponse(w, http.StatusBadRequest, "Invalid wallet address format: "+err.Error())
		return
	}

	// Получаем список пользователей (только незабаненных)
	query := `
		SELECT 
			uw.telegram_id,
			COALESCE(u.username, '') as username
		FROM ads.user_wallets uw
		LEFT JOIN ads.users u ON uw.telegram_id = u.telegram_id
		WHERE uw.wallet_address = $1 AND uw.ban = false
		ORDER BY uw.telegram_id
	`
	rows, err := h.db.Query(query, normalizedAddress)
	if err != nil {
		log.Printf("❌ Ошибка получения пользователей: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, "Database error: "+err.Error())
		return
	}
	defer rows.Close()

	var users []WalletUser
	for rows.Next() {
		var user WalletUser
		var username sql.NullString
		if err := rows.Scan(&user.TelegramID, &username); err != nil {
			log.Printf("❌ Ошибка сканирования пользователя: %v", err)
			continue
		}
		if username.Valid {
			user.Username = username.String
		}
		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		log.Printf("❌ Ошибка при итерации по пользователям: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, "Database error: "+err.Error())
		return
	}

	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"users":   users,
		"count":   len(users),
	})
}

// BanWalletUser банит связь между пользователем и кошельком
// POST /api/wallet/users/ban
func (h *AuthHandler) BanWalletUser(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		WalletAddress string `json:"wallet_address"`
		TelegramID    int64  `json:"telegram_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}

	if req.WalletAddress == "" || req.TelegramID == 0 {
		http.Error(w, "wallet_address and telegram_id are required", http.StatusBadRequest)
		return
	}

	// Нормализуем адрес
	normalizedAddress, err := normalizeWalletAddress(req.WalletAddress)
	if err != nil {
		log.Printf("❌ Ошибка нормализации адреса: %v", err)
		http.Error(w, "Invalid wallet address format: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Устанавливаем ban = true
	updateQuery := `
		UPDATE ads.user_wallets 
		SET ban = true 
		WHERE wallet_address = $1 AND telegram_id = $2
	`
	result, err := h.db.Exec(updateQuery, normalizedAddress, req.TelegramID)
	if err != nil {
		log.Printf("❌ Ошибка бана пользователя: %v", err)
		http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		log.Printf("❌ Ошибка получения rows affected: %v", err)
		http.Error(w, "Database error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if rowsAffected == 0 {
		http.Error(w, "User not found for this wallet", http.StatusNotFound)
		return
	}

	log.Printf("✅ Пользователь telegram_id=%d забанен для кошелька %s", req.TelegramID, normalizedAddress)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":        true,
		"message":        "User banned successfully",
		"wallet_address": normalizedAddress,
		"telegram_id":    req.TelegramID,
	})
}

// CheckToken проверяет валидность JWT токена
// Токен должен быть передан в заголовке Authorization: Bearer <token>
// GET /api/auth/check
func (h *AuthHandler) CheckToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Получаем токен из заголовка Authorization
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"error":   "Authorization header is required",
		})
		return
	}

	// Проверяем формат "Bearer <token>"
	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || parts[0] != "Bearer" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"error":   "Invalid authorization header format",
		})
		return
	}

	tokenString := parts[1]

	// Валидируем токен
	claims, err := auth.ValidateToken(tokenString)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"error":   "Invalid or expired token",
			"message": err.Error(),
		})
		return
	}

	// Токен валиден
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":        true,
		"wallet_address": claims.WalletAddress,
		"message":        "Token is valid",
	})
}
