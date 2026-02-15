package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ad_market/internal/database"
	"ad_market/internal/middleware"
	"ad_market/internal/models"
	tonutils "ad_market/internal/ton"

	"github.com/xssnick/tonutils-go/address"
)

type ContractsHandler struct{}

func NewContractsHandler() *ContractsHandler {
	return &ContractsHandler{}
}

// normalizeWalletAddressForDB нормализует адрес кошелька в user-friendly формат для хранения в БД
func normalizeWalletAddressForDB(addrStr string) (string, error) {
	if len(addrStr) == 0 {
		return "", fmt.Errorf("empty address")
	}

	// Парсим адрес используя tonutils-go
	addr, err := address.ParseAddr(addrStr)
	if err != nil {
		return "", fmt.Errorf("failed to parse address: %w", err)
	}

	// Возвращаем адрес в user-friendly формате
	return addr.String(), nil
}

// GenerateDeployURL генерирует URL для деплоя контракта для поста
// POST /contracts/generate-deploy/{post_id}
func (h *ContractsHandler) GenerateDeployURL(w http.ResponseWriter, r *http.Request) {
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
	path := strings.TrimPrefix(r.URL.Path, "/contracts/generate-deploy/")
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

	// Вызываем внутренний метод генерации
	result, err := h.generateDeployURLInternal(walletAddress, postID)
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

// generateDeployURLInternal выполняет логику генерации URL деплоя
// Возвращает результат или ошибку (ошибки уже записаны в ResponseWriter)
func (h *ContractsHandler) generateDeployURLInternal(walletAddress string, postID int64) (*models.GenerateDeployURLResponse, error) {
	log.Printf("🔗 Генерация URL деплоя для поста ID=%d, кошелек: %s", postID, walletAddress)

	// Проверяем, что пользователь является рекламодателем и пост в статусе "согласован владельцем канала"
	var canGenerate bool
	var currentContractStatus string
	var priceNano int64 // price_ton в БД хранится в nanoTON
	var startTime, endTime time.Time
	var channelID string

	err := database.DB.QueryRow(`
		SELECT 
			p.advertiser_id IN (
				SELECT DISTINCT telegram_id 
				FROM ads.user_wallets 
				WHERE wallet_address = $2 AND ban = false
			) as is_advertiser,
			p.contract_status,
			p.price_ton,
			p.start_time AT TIME ZONE 'UTC',
			p.end_time AT TIME ZONE 'UTC',
			p.channel_id
		FROM ads.posts p
		WHERE p.id = $1
	`, postID, walletAddress).Scan(&canGenerate, &currentContractStatus, &priceNano, &startTime, &endTime, &channelID)

	if err != nil {
		log.Printf("❌ Ошибка при получении данных поста: %v", err)
		return nil, fmt.Errorf("failed to get post: %w", err)
	}

	// Конвертируем время в UTC (время из БД уже в UTC благодаря AT TIME ZONE 'UTC', но убеждаемся)
	startTime = startTime.UTC()
	endTime = endTime.UTC()

	if !canGenerate {
		return nil, fmt.Errorf("user is not the advertiser for this post")
	}

	if currentContractStatus != "согласован владельцем канала" {
		return nil, fmt.Errorf("post must be 'согласован владельцем канала' to generate deploy URL, current status: %s", currentContractStatus)
	}

	// Проверяем, есть ли уже контракт для этого поста
	existingContract, err := database.GetDealContractByPostID(postID)
	if err != nil {
		log.Printf("❌ Ошибка при проверке существующего контракта: %v", err)
		return nil, fmt.Errorf("failed to check existing contract: %w", err)
	}

	if existingContract != nil {
		// Возвращаем существующий контракт
		log.Printf("✅ Контракт уже существует для поста ID=%d", postID)
		return &models.GenerateDeployURLResponse{
			Success:         true,
			DeployURL:       existingContract.DeployURL,
			ContractAddress: existingContract.ContractAddress,
			InitValue:       uint64(existingContract.PriceNano + existingContract.FeeNano),
			Contract:        existingContract,
			Message:         "Contract already exists",
		}, nil
	}

	// Получаем адрес кошелька издателя (владельца канала)
	publisherAddressRaw, err := database.GetPostPublisherWalletAddress(postID)
	if err != nil {
		log.Printf("❌ Ошибка при получении адреса издателя: %v", err)
		return nil, fmt.Errorf("failed to get publisher address: %w", err)
	}

	// Нормализуем адреса в user-friendly формат для хранения в БД
	normalizedAdvertiserAddress, err := normalizeWalletAddressForDB(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка нормализации адреса рекламодателя: %v", err)
		return nil, fmt.Errorf("invalid advertiser address: %w", err)
	}

	normalizedPublisherAddress, err := normalizeWalletAddressForDB(publisherAddressRaw)
	if err != nil {
		log.Printf("❌ Ошибка нормализации адреса издателя: %v", err)
		return nil, fmt.Errorf("invalid publisher address: %w", err)
	}

	// Парсим адреса для создания контракта (используем оригинальные адреса для парсинга)
	advertiserAddr, err := tonutils.ParseAddressString(normalizedAdvertiserAddress)
	if err != nil {
		log.Printf("❌ Ошибка парсинга адреса рекламодателя: %v", err)
		return nil, fmt.Errorf("invalid advertiser address: %w", err)
	}

	publisherAddr, err := tonutils.ParseAddressString(normalizedPublisherAddress)
	if err != nil {
		log.Printf("❌ Ошибка парсинга адреса издателя: %v", err)
		return nil, fmt.Errorf("invalid publisher address: %w", err)
	}

	feeNano := int64(10_000_000)

	// Конвертируем в tlb.Coins (priceNano уже в nanoTON)
	priceCoins := tonutils.ConvertNanoToCoins(priceNano)
	feeCoins := tonutils.ConvertNanoToCoins(feeNano)

	// Убеждаемся, что время в UTC
	startTimeUTC := startTime.UTC()
	endTimeUTC := endTime.UTC()

	// Создаем конфигурацию контракта
	// Время передаем в UTC в секундах (unix timestamp)
	contractData := tonutils.ContractDealData{
		DealID:       uint64(postID),
		StatusMask:   0, // Pending - сделка не оплачена
		Price:        priceCoins,
		Fee:          feeCoins,
		StartTime:    tonutils.ConvertTimeToUnixTimestamp(startTimeUTC), // UTC в секундах
		EndTime:      tonutils.ConvertTimeToUnixTimestamp(endTimeUTC),   // UTC в секундах
		IncidentTime: 120,                                               // 120 секунд по умолчанию
		Advertiser:   advertiserAddr,
		Publisher:    publisherAddr,
	}

	// Генерируем URL деплоя
	deployResult, err := tonutils.GenerateSendInitURL(contractData)
	if err != nil {
		log.Printf("❌ Ошибка генерации URL деплоя: %v", err)
		return nil, fmt.Errorf("failed to generate deploy URL: %w", err)
	}

	// Создаем запись о контракте в БД (используем нормализованные адреса)
	// Время сохраняем в UTC в секундах (unix timestamp)
	contract := &models.DealContract{
		PostID:            postID,
		ContractAddress:   deployResult.ContractAddr,
		DealID:            postID,
		DeployURL:         deployResult.DeployURL,
		AdvertiserAddress: normalizedAdvertiserAddress,
		PublisherAddress:  normalizedPublisherAddress,
		PriceNano:         priceNano, // priceNano уже в nanoTON
		FeeNano:           feeNano,
		StartTime:         fmt.Sprintf("%d", startTimeUTC.Unix()), // Unix timestamp в секундах (UTC)
		EndTime:           fmt.Sprintf("%d", endTimeUTC.Unix()),   // Unix timestamp в секундах (UTC)
		IncidentTime:      120,                                    // 120 секунд по умолчанию
		StatusMask:        0,
		IsDeployed:        false,
	}

	createdContract, err := database.CreateDealContract(contract)
	if err != nil {
		log.Printf("❌ Ошибка создания контракта в БД: %v", err)
		return nil, fmt.Errorf("failed to create contract: %w", err)
	}

	log.Printf("✅ URL деплоя сгенерирован для поста ID=%d, контракт: %s", postID, deployResult.ContractAddr)

	return &models.GenerateDeployURLResponse{
		Success:         true,
		DeployURL:       deployResult.DeployURL,
		ContractAddress: deployResult.ContractAddr,
		InitValue:       deployResult.InitValue,
		Contract:        createdContract,
		Message:         "Deploy URL generated successfully",
	}, nil
}

// ConfirmContract проверяет статус контракта после деплоя и обновляет статус поста
// POST /contracts/confirm/{contract_address}
func (h *ContractsHandler) ConfirmContract(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем адрес контракта из пути
	path := strings.TrimPrefix(r.URL.Path, "/contracts/confirm/")
	if path == "" {
		ErrorResponse(w, http.StatusBadRequest, "Contract address is required")
		return
	}

	contractAddress := strings.TrimSpace(path)

	log.Printf("✅ Проверка контракта %s для кошелька %s", contractAddress)

	// Получаем контракт из БД
	contract, err := database.GetDealContractByAddress(contractAddress)
	if err != nil {
		log.Printf("❌ Ошибка при получении контракта: %v", err)
		http.Error(w, fmt.Sprintf("Failed to get contract: %v", err), http.StatusInternalServerError)
		return
	}

	if contract == nil {
		http.Error(w, "Contract not found", http.StatusNotFound)
		return
	}

	// Нормализуем адрес для сравнения
	normalizedWalletAddress, err := normalizeWalletAddressForDB(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка нормализации адреса: %v", err)
		http.Error(w, fmt.Sprintf("Invalid wallet address: %v", err), http.StatusBadRequest)
		return
	}

	// Проверяем, что пользователь является рекламодателем (сравниваем нормализованные адреса)
	if contract.AdvertiserAddress != normalizedWalletAddress {
		ErrorResponse(w, http.StatusForbidden, "User is not the advertiser for this contract")
		return
	}

	// Проверяем статус контракта в блокчейне
	isDeployed, statusMask, err := tonutils.CheckContractStatus(contractAddress)
	if err != nil {
		log.Printf("⚠️ Ошибка проверки статуса контракта в блокчейне: %v", err)
		// Продолжаем с данными из БД, но логируем ошибку
		isDeployed = contract.IsDeployed
		statusMask = contract.StatusMask
	}

	// Проверяем, что контракт задеплоен
	if !isDeployed {
		JSONResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success":     false,
			"message":     "Contract is not deployed yet",
			"is_deployed": false,
		})
		return
	}

	// Проверяем, что контракт оплачен (бит 0 = 1)
	if !tonutils.IsContractPaid(statusMask) {
		JSONResponse(w, http.StatusBadRequest, map[string]interface{}{
			"success":     false,
			"message":     "Contract is not paid yet",
			"status_mask": statusMask,
			"is_paid":     false,
		})
		return
	}

	// Обновляем статус контракта в БД
	err = database.UpdateContractDeploymentStatus(contractAddress, true, statusMask)
	if err != nil {
		log.Printf("❌ Ошибка обновления статуса контракта: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to update contract status: %v", err))
		return
	}

	// Обновляем статус поста на "оплачен" (если еще не обновлен)
	_, err = database.DB.Exec(`
		UPDATE ads.posts 
		SET contract_status = 'контракт оплачен рекламодателем', updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND contract_status != 'контракт оплачен рекламодателем'
	`, contract.PostID)

	if err != nil {
		log.Printf("⚠️ Ошибка обновления статуса поста: %v", err)
		// Не возвращаем ошибку, так как контракт уже обновлен
	}

	log.Printf("✅ Контракт %s подтвержден, статус поста ID=%d обновлен", contractAddress, contract.PostID)

	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"success":          true,
		"message":          "Contract confirmed successfully",
		"contract_address": contractAddress,
		"status_mask":      statusMask,
		"is_paid":          true,
		"post_id":          contract.PostID,
	})
}

// CheckContractStatus принудительно проверяет статус контракта в блокчейне
// POST /contracts/check-status/{contract_address}
func (h *ContractsHandler) CheckContractStatus(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodPost) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем адрес контракта из пути
	path := strings.TrimPrefix(r.URL.Path, "/contracts/check-status/")
	if path == "" {
		ErrorResponse(w, http.StatusBadRequest, "Contract address is required")
		return
	}

	contractAddress := strings.TrimSpace(path)

	log.Printf("🔍 Принудительная проверка статуса контракта %s для кошелька %s", contractAddress, walletAddress)

	// Получаем контракт из БД
	contract, err := database.GetDealContractByAddress(contractAddress)
	if err != nil {
		log.Printf("❌ Ошибка при получении контракта: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get contract: %v", err))
		return
	}

	if contract == nil {
		ErrorResponse(w, http.StatusNotFound, "Contract not found")
		return
	}

	// Нормализуем адрес для сравнения
	normalizedWalletAddress, err := normalizeWalletAddressForDB(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка нормализации адреса: %v", err)
		ErrorResponse(w, http.StatusBadRequest, fmt.Sprintf("Invalid wallet address: %v", err))
		return
	}

	// Проверяем права доступа (рекламодатель или издатель) - сравниваем нормализованные адреса
	if contract.AdvertiserAddress != normalizedWalletAddress && contract.PublisherAddress != normalizedWalletAddress {
		ErrorResponse(w, http.StatusForbidden, "User is not authorized to check this contract")
		return
	}

	// Проверяем статус контракта в блокчейне
	isDeployed, statusMask, err := tonutils.CheckContractStatus(contractAddress)
	if err != nil {
		log.Printf("⚠️ Ошибка проверки статуса контракта в блокчейне: %v", err)
		// Возвращаем данные из БД, но указываем, что проверка не удалась
		cancelBits := tonutils.GetContractCancelBits(contract.StatusMask)
		JSONResponse(w, http.StatusOK, models.CheckContractStatusResponse{
			Success:             false,
			ContractAddress:     contractAddress,
			IsDeployed:          contract.IsDeployed,
			StatusMask:          contract.StatusMask,
			IsPaid:              tonutils.IsContractPaid(contract.StatusMask),
			IsConfirmed:         tonutils.IsContractConfirmed(contract.StatusMask),
			IsCancelled:         tonutils.IsContractCancelled(contract.StatusMask),
			CancelBits:          cancelBits,
			IsSuccess:           tonutils.IsContractSuccess(contract.StatusMask),
			IsIncident:          tonutils.IsContractIncident(contract.StatusMask),
			IsIncidentCompleted: tonutils.IsContractIncidentCompleted(contract.StatusMask),
			PostID:              contract.PostID,
			Message:             fmt.Sprintf("Failed to check contract status in blockchain: %v", err),
		})
		return
	}

	// Обновляем статус в БД
	err = database.UpdateContractDeploymentStatus(contractAddress, isDeployed, statusMask)
	if err != nil {
		log.Printf("⚠️ Ошибка обновления статуса контракта в БД: %v", err)
		// Продолжаем, так как данные из блокчейна уже получены
	}

	// Получаем полные данные из блокчейна для обновления всех полей в ads.posts
	var dealData *tonutils.DealDataResponse
	if isDeployed {
		ctx := r.Context()
		client, err := tonutils.NewTonAPIClient(ctx)
		if err != nil {
			log.Printf("⚠️ Ошибка создания TonAPI клиента: %v", err)
		} else {
			addr, err := address.ParseAddr(contractAddress)
			if err != nil {
				log.Printf("⚠️ Ошибка парсинга адреса контракта: %v", err)
			} else {
				dealData, err = client.GetDealData(ctx, addr)
				if err != nil {
					log.Printf("⚠️ Ошибка получения данных контракта из блокчейна: %v", err)
				} else if dealData != nil && dealData.IsDeployed {
					log.Printf("✅ Получены данные контракта из блокчейна: price=%s, startTime=%s, endTime=%s",
						dealData.PriceTON, dealData.StartTimeStr, dealData.EndTimeStr)
				}
			}
		}
	}

	// Обновляем статусы поста на основе всех битов statusMask контракта
	if isDeployed {
		var contractStatus string
		var postStatus string

		// Получаем текущий статус из БД, чтобы не потерять его если контракт не оплачен
		var currentContractStatus sql.NullString
		err = database.DB.QueryRow(`
			SELECT contract_status 
			FROM ads.posts 
			WHERE id = $1
		`, contract.PostID).Scan(&currentContractStatus)
		if err != nil {
			log.Printf("⚠️ Ошибка получения текущего contract_status поста: %v", err)
		}

		// Определяем статус контракта (contract_status)
		isPaid := tonutils.IsContractPaid(statusMask)
		isConfirmed := tonutils.IsContractConfirmed(statusMask)

		log.Printf("🔍 Проверка статуса контракта для поста ID=%d: isDeployed=%v, statusMask=%d, isPaid=%v, isConfirmed=%v, currentContractStatus=%v",
			contract.PostID, isDeployed, statusMask, isPaid, isConfirmed, currentContractStatus)

		if isPaid {
			if isConfirmed {
				contractStatus = "контракт подтвержден владельцем канала"
			} else {
				contractStatus = "контракт оплачен рекламодателем"
			}
			log.Printf("✅ Контракт оплачен, устанавливаем contractStatus='%s'", contractStatus)
		} else {
			// Если контракт не оплачен, сохраняем текущий статус если он был согласован или оплачен
			// Иначе ставим "отправлен на рассмотрение рекламодателем"
			if currentContractStatus.Valid {
				currentStatus := currentContractStatus.String
				if currentStatus == "согласован владельцем канала" ||
					currentStatus == "контракт оплачен рекламодателем" ||
					currentStatus == "контракт подтвержден владельцем канала" {
					// Сохраняем текущий статус, не перезаписываем
					contractStatus = currentStatus
					log.Printf("ℹ️ Контракт не оплачен, сохраняем текущий статус: '%s'", contractStatus)
				} else {
					contractStatus = "отправлен на рассмотрение рекламодателем"
					log.Printf("ℹ️ Контракт не оплачен, устанавливаем статус: 'отправлен на рассмотрение рекламодателем' (было: '%s')", currentStatus)
				}
			} else {
				contractStatus = "отправлен на рассмотрение рекламодателем"
				log.Printf("ℹ️ Контракт не оплачен, устанавливаем статус: 'отправлен на рассмотрение рекламодателем' (текущий статус не найден)")
			}
		}

		// Проверяем отмену (биты 2-3)
		cancelBits := tonutils.GetContractCancelBits(statusMask)
		log.Printf("🔍 Проверка отмены контракта: cancelBits=%d (биты 2-3 из statusMask=%d)", cancelBits, statusMask)
		if cancelBits != 0 {
			switch cancelBits {
			case 0b01: // Отменен рекламодателем
				contractStatus = "контракт отменен рекламодателем"
			case 0b10: // Отменен из-за просрочки
				contractStatus = "контракт просрочен"
			case 0b11: // Отменен издателем
				contractStatus = "контракт отменен владельцем канала"
			default:
				contractStatus = "контракт отменен"
			}
			log.Printf("⚠️ Контракт отменен, устанавливаем contractStatus='%s'", contractStatus)
		} else {
			log.Printf("✅ Контракт не отменен, contractStatus остается '%s'", contractStatus)
		}

		// Определяем статус поста (post_status)
		// Важно: "опубликован" устанавливается только когда пост действительно опубликован в канале (есть published_message_id)
		// Проверяем текущий статус поста перед обновлением
		var currentPublishedMessageID sql.NullInt64
		var currentPostStatus sql.NullString
		err = database.DB.QueryRow(`
			SELECT published_message_id, post_status 
			FROM ads.posts 
			WHERE id = $1
		`, contract.PostID).Scan(&currentPublishedMessageID, &currentPostStatus)

		if err != nil {
			log.Printf("⚠️ Ошибка получения текущего статуса поста: %v", err)
		}

		// Определяем статус поста на основе статуса контракта
		if tonutils.IsContractSuccess(statusMask) {
			contractStatus = "контракт успешно закрыт"
			postStatus = "завершил публикацию"
		} else if tonutils.IsContractIncidentCompleted(statusMask) {
			contractStatus = "инцидент закрыт"
			if currentPublishedMessageID.Valid {
				postStatus = "удален из-за инцидента"
			}
		} else if tonutils.IsContractIncident(statusMask) {
			contractStatus = "контракт в инциденте"
			if currentPublishedMessageID.Valid {
				postStatus = "удален из-за инцидента"
			}
		} else if cancelBits != 0 {
			// Если отменен после публикации
			if currentPublishedMessageID.Valid {
				// Пост был опубликован, значит отменен после публикации
				if cancelBits == 0b01 {
					postStatus = "удален из-за отмены со стороны рекламодателя"
				} else if cancelBits == 0b11 {
					postStatus = "удален из-за отмены со стороны владельца канала"
				}
			}
			// Если пост не был опубликован, не меняем post_status при отмене
		} else if tonutils.IsContractConfirmed(statusMask) {
			// Контракт подтвержден владельцем канала - проверяем, опубликован ли пост
			if currentPublishedMessageID.Valid {
				// Пост уже опубликован в канале
				postStatus = "опубликован"
			} else {
				// Пост еще не опубликован, устанавливаем "ждет публикации"
				postStatus = "ждет публикации"
			}
		} else if tonutils.IsContractPaid(statusMask) {
			// Контракт только оплачен, но еще не подтвержден - пост не готов к публикации
			// Не устанавливаем post_status, оставляем текущий или NULL
			// postStatus остается пустым, чтобы не перезаписывать текущий статус
		}

		// Обновляем статусы и данные поста в БД из блокчейна
		updateQuery := `
			UPDATE ads.posts 
			SET updated_at = CURRENT_TIMESTAMP`
		args := []interface{}{}
		argIndex := 1

		if contractStatus != "" {
			updateQuery += fmt.Sprintf(", contract_status = $%d", argIndex)
			args = append(args, contractStatus)
			log.Printf("📝 Добавляем contract_status='%s' в UPDATE запрос", contractStatus)
			argIndex++
		} else {
			log.Printf("⚠️ contractStatus пустой, не обновляем contract_status в БД")
		}

		if postStatus != "" {
			updateQuery += fmt.Sprintf(", post_status = $%d", argIndex)
			args = append(args, postStatus)
			log.Printf("📝 Добавляем post_status='%s' в UPDATE запрос", postStatus)
			argIndex++
		}

		// Обновляем данные из блокчейна, если они получены
		if dealData != nil && dealData.IsDeployed {
			// Обновляем start_time и end_time из блокчейна
			if dealData.StartTime > 0 {
				startTime := time.Unix(int64(dealData.StartTime), 0)
				updateQuery += fmt.Sprintf(", start_time = $%d", argIndex)
				args = append(args, startTime)
				argIndex++
			}
			if dealData.EndTime > 0 {
				endTime := time.Unix(int64(dealData.EndTime), 0)
				updateQuery += fmt.Sprintf(", end_time = $%d", argIndex)
				args = append(args, endTime)
				argIndex++
			}
			// Обновляем price_ton из блокчейна (конвертируем из nanotons)
			if dealData.Price != "" {
				priceNano, err := strconv.ParseInt(dealData.Price, 10, 64)
				if err == nil {
					priceTON := priceNano / 1e9 // конвертируем в TON
					updateQuery += fmt.Sprintf(", price_ton = $%d", argIndex)
					args = append(args, priceTON)
					argIndex++
				}
			}
		}

		updateQuery += fmt.Sprintf(" WHERE id = $%d", argIndex)
		args = append(args, contract.PostID)

		log.Printf("🔍 Выполняем UPDATE запрос для поста ID=%d: query='%s', args=%v", contract.PostID, updateQuery, args)
		_, err = database.DB.Exec(updateQuery, args...)
		if err != nil {
			log.Printf("⚠️ Ошибка обновления данных поста: %v", err)
		} else {
			log.Printf("✅ Данные поста ID=%d обновлены из блокчейна: contract_status='%s', post_status='%s'",
				contract.PostID, contractStatus, postStatus)
			if dealData != nil && dealData.IsDeployed {
				log.Printf("   Также обновлены: start_time=%s, end_time=%s, price_ton=%s TON",
					dealData.StartTimeStr, dealData.EndTimeStr, dealData.PriceTON)
			}
		}

		// Проверяем, нужно ли удалить пост из канала (если контракт отменен, в инциденте или успешно завершен)
		isCancelled := tonutils.IsContractCancelled(statusMask)
		isIncident := tonutils.IsContractIncident(statusMask)
		isSuccess := tonutils.IsContractSuccess(statusMask)

		if (isCancelled || isIncident || isSuccess) && contract.PostID > 0 {
			// Проверяем, был ли пост опубликован
			var publishedMessageID sql.NullInt64
			err := database.DB.QueryRow(`
				SELECT published_message_id 
				FROM ads.posts 
				WHERE id = $1
			`, contract.PostID).Scan(&publishedMessageID)

			if err == nil && publishedMessageID.Valid {
				// Пост был опубликован - удаляем его из канала
				reason := "отменен или в инциденте"
				if isSuccess {
					reason = "успешно завершен"
				} else if isIncident {
					reason = "в инциденте"
				} else if isCancelled {
					reason = "отменен"
				}
				log.Printf("🗑️ Контракт %s, удаляем пост ID=%d из канала", reason, contract.PostID)
				if bot != nil {
					if err := bot.DeletePost(contract.PostID); err != nil {
						log.Printf("⚠️ Ошибка удаления поста ID=%d из канала: %v", contract.PostID, err)
					} else {
						log.Printf("✅ Пост ID=%d успешно удален из канала", contract.PostID)
					}
				} else {
					log.Printf("⚠️ Бот не инициализирован, не удалось удалить пост ID=%d", contract.PostID)
				}
			}
		}
	}

	log.Printf("✅ Статус контракта %s проверен: deployed=%v, statusMask=%d", contractAddress, isDeployed, statusMask)

	// Получаем все статусы из statusMask
	cancelBits := tonutils.GetContractCancelBits(statusMask)

	SuccessResponse(w, http.StatusOK, models.CheckContractStatusResponse{
		Success:             true,
		ContractAddress:     contractAddress,
		IsDeployed:          isDeployed,
		StatusMask:          statusMask,
		IsPaid:              tonutils.IsContractPaid(statusMask),
		IsConfirmed:         tonutils.IsContractConfirmed(statusMask),
		IsCancelled:         tonutils.IsContractCancelled(statusMask),
		CancelBits:          cancelBits,
		IsSuccess:           tonutils.IsContractSuccess(statusMask),
		IsIncident:          tonutils.IsContractIncident(statusMask),
		IsIncidentCompleted: tonutils.IsContractIncidentCompleted(statusMask),
		PostID:              contract.PostID,
		Message:             "Contract status checked and updated successfully",
	})
}

// GetContractByPostID получает контракт по ID поста
// GET /contracts/post/{post_id}
func (h *ContractsHandler) GetContractByPostID(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodGet) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем ID поста из пути
	path := strings.TrimPrefix(r.URL.Path, "/contracts/post/")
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

	// Получаем контракт
	contract, err := database.GetDealContractByPostID(postID)
	if err != nil {
		log.Printf("❌ Ошибка при получении контракта: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get contract: %v", err))
		return
	}

	if contract == nil {
		JSONResponse(w, http.StatusOK, map[string]interface{}{
			"success":  false,
			"message":  "Contract not found for this post",
			"contract": nil,
		})
		return
	}

	// Нормализуем адрес для сравнения
	normalizedWalletAddress, err := normalizeWalletAddressForDB(walletAddress)
	if err != nil {
		log.Printf("❌ Ошибка нормализации адреса: %v", err)
		ErrorResponse(w, http.StatusBadRequest, fmt.Sprintf("Invalid wallet address: %v", err))
		return
	}

	// Проверяем права доступа - сравниваем нормализованные адреса
	if contract.AdvertiserAddress != normalizedWalletAddress && contract.PublisherAddress != normalizedWalletAddress {
		ErrorResponse(w, http.StatusForbidden, "User is not authorized to view this contract")
		return
	}

	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"contract": contract,
	})
}

// GetContractData получает полные данные контракта Deal из блокчейна
// GET /contracts/data/{contract_address}
func (h *ContractsHandler) GetContractData(w http.ResponseWriter, r *http.Request) {
	if HandleMethodNotAllowed(w, r, http.MethodGet) {
		return
	}

	// Извлекаем адрес кошелька из заголовка (установлен AuthMiddleware)
	walletAddress := middleware.GetWalletAddressFromRequest(r)
	if walletAddress == "" {
		ErrorResponse(w, http.StatusUnauthorized, "Wallet address not found in token")
		return
	}

	// Извлекаем адрес контракта из пути
	path := strings.TrimPrefix(r.URL.Path, "/contracts/data/")
	if path == "" {
		ErrorResponse(w, http.StatusBadRequest, "Contract address is required")
		return
	}

	contractAddress := strings.TrimSpace(path)

	// Парсим адрес контракта
	addr, err := tonutils.ParseAddressString(contractAddress)
	if err != nil {
		log.Printf("❌ Ошибка парсинга адреса контракта: %v", err)
		ErrorResponse(w, http.StatusBadRequest, fmt.Sprintf("Invalid contract address: %v", err))
		return
	}

	// Проверяем права доступа - получаем контракт из БД
	contract, err := database.GetDealContractByAddress(contractAddress)
	if err != nil {
		log.Printf("❌ Ошибка при получении контракта из БД: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get contract: %v", err))
		return
	}

	if contract != nil {
		// Нормализуем адрес для сравнения
		normalizedWalletAddress, err := normalizeWalletAddressForDB(walletAddress)
		if err == nil {
			// Проверяем права доступа
			if contract.AdvertiserAddress != normalizedWalletAddress && contract.PublisherAddress != normalizedWalletAddress {
				ErrorResponse(w, http.StatusForbidden, "User is not authorized to view this contract")
				return
			}
		}
	}

	// Создаем TonAPI клиент
	ctx := context.Background()
	client, err := tonutils.NewTonAPIClient(ctx)
	if err != nil {
		log.Printf("❌ Ошибка создания TonAPI клиента: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to create TonAPI client: %v", err))
		return
	}

	// Получаем данные контракта из блокчейна
	dealData, err := client.GetDealData(ctx, &addr)
	if err != nil {
		log.Printf("❌ Ошибка получения данных контракта: %v", err)
		ErrorResponse(w, http.StatusInternalServerError, fmt.Sprintf("Failed to get contract data: %v", err))
		return
	}

	SuccessResponse(w, http.StatusOK, map[string]interface{}{
		"success":       true,
		"contract_data": dealData,
		"explorer_url":  fmt.Sprintf("https://testnet.tonscan.org/address/%s", contractAddress),
	})
}
