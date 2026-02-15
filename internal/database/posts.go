package database

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	"ad_market/internal/models"
)

// CreatePostFromDraft создает пост из черновика
func CreatePostFromDraft(walletAddress string, req models.CreatePostRequest) (*models.PostResponse, error) {
	// Проверяем, что черновик принадлежит любому из пользователей, связанных с данным кошельком
	var draftAdvertiserID int64
	var postParams interface{} // post_type
	var descriptionText sql.NullString
	var entitiesJSON, captionEntitiesJSON sql.NullString

	err := DB.QueryRow(`
		SELECT dp.advertiser_id, dp.post_params, dp.description_text, 
		       dp.entities_json, dp.caption_entities_json
		FROM ads.drafts_posts dp
		WHERE dp.id = $1 
		AND dp.advertiser_id IN (
			SELECT DISTINCT telegram_id 
			FROM ads.user_wallets 
			WHERE wallet_address = $2 AND ban = false
		)
	`, req.DraftID, walletAddress).Scan(&draftAdvertiserID, &postParams, &descriptionText, &entitiesJSON, &captionEntitiesJSON)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("draft not found or does not belong to user")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get draft: %w", err)
	}

	// Парсим время
	var startTime, endTime *time.Time
	if req.StartTime != "" {
		t, err := time.Parse(time.RFC3339, req.StartTime)
		if err != nil {
			return nil, fmt.Errorf("invalid start_time format: %w", err)
		}
		startTime = &t
	}
	if req.EndTime != "" {
		t, err := time.Parse(time.RFC3339, req.EndTime)
		if err != nil {
			return nil, fmt.Errorf("invalid end_time format: %w", err)
		}
		endTime = &t
	}

	// Создаем пост
	var postID int64

	query := `
		INSERT INTO ads.posts (
			advertiser_id,
			channel_id,
			post_params,
			description_text,
			entities_json,
			caption_entities_json,
			contract_status,
			post_status,
			start_time,
			end_time,
			price_ton
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, contract_status, post_status
	`

	var startTimeVal, endTimeVal interface{}
	if startTime != nil {
		startTimeVal = *startTime
	}
	if endTime != nil {
		endTimeVal = *endTime
	}

	var descriptionVal interface{}
	if descriptionText.Valid {
		descriptionVal = descriptionText.String
	}

	var entitiesJSONVal, captionEntitiesJSONVal interface{}
	if entitiesJSON.Valid && entitiesJSON.String != "" {
		entitiesJSONVal = entitiesJSON.String
	}
	if captionEntitiesJSON.Valid && captionEntitiesJSON.String != "" {
		captionEntitiesJSONVal = captionEntitiesJSON.String
	}

		var contractStatus, postStatus sql.NullString
		err = DB.QueryRow(
		query,
		draftAdvertiserID,
		req.ChannelID,
		postParams,
		descriptionVal,
		entitiesJSONVal,
		captionEntitiesJSONVal,
		"отправлен на рассмотрение рекламодателем", // contract_status
		nil,         // post_status (NULL пока не опубликован)
		startTimeVal,
		endTimeVal,
		req.PriceTon,
	).Scan(&postID, &contractStatus, &postStatus)

	if err != nil {
		log.Printf("❌ Ошибка создания поста: %v", err)
		return nil, fmt.Errorf("failed to create post: %w", err)
	}

	log.Printf("✅ Создан пост ID=%d из черновика ID=%d для канала %s (рекламодатель: %d)", postID, req.DraftID, req.ChannelID, draftAdvertiserID)

	response := &models.PostResponse{
		ID:               postID,
		AdvertiserID:     draftAdvertiserID,
		ChannelID:        req.ChannelID,
		ContractStatus:   contractStatus.String,
		PostStatus: func() string {
			if postStatus.Valid {
				return postStatus.String
			}
			return ""
		}(),
		PriceTon:         req.PriceTon,
	}

	if descriptionText.Valid {
		response.Description = descriptionText.String
	}
	if startTime != nil {
		response.StartTime = startTime.Format(time.RFC3339)
	}
	if endTime != nil {
		response.EndTime = endTime.Format(time.RFC3339)
	}

	return response, nil
}

// GetMyPosts получает посты пользователя по адресу кошелька с фильтрацией
// Возвращает посты от всех Telegram аккаунтов, связанных с данным кошельком
func GetMyPosts(walletAddress string, filters models.PostFilters) ([]models.PostResponse, error) {
	log.Printf("📝 Поиск постов для кошелька %s с фильтрами: role=%s, status=%s", walletAddress, filters.Role, filters.Status)

	// Строим WHERE условия
	whereConditions := []string{}
	args := []interface{}{walletAddress}
	argIndex := 1

	// Фильтр по роли - используем подзапрос для всех пользователей кошелька
	var roleCondition string
	if filters.Role == "advertiser" {
		roleCondition = `p.advertiser_id IN (
			SELECT DISTINCT telegram_id 
			FROM ads.user_wallets 
			WHERE wallet_address = $1 AND ban = false
		)`
	} else if filters.Role == "channel_owner" {
		roleCondition = `EXISTS (
			SELECT 1 FROM ads.user_channels uc 
			WHERE uc.channel_id = p.channel_id
			AND uc.telegram_id IN (
				SELECT DISTINCT telegram_id 
				FROM ads.user_wallets 
				WHERE wallet_address = $1 AND ban = false
			)
		)`
	} else {
		// "all" или пусто - показываем все посты от всех пользователей кошелька
		roleCondition = `(p.advertiser_id IN (
			SELECT DISTINCT telegram_id 
			FROM ads.user_wallets 
			WHERE wallet_address = $1 AND ban = false
		) OR EXISTS (
			SELECT 1 FROM ads.user_channels uc 
			WHERE uc.channel_id = p.channel_id
			AND uc.telegram_id IN (
				SELECT DISTINCT telegram_id 
				FROM ads.user_wallets 
				WHERE wallet_address = $1 AND ban = false
			)
		))`
	}
	whereConditions = append(whereConditions, roleCondition)

	// Фильтр по статусу (ищем в обоих полях)
	if filters.Status != "" && filters.Status != "all" {
		argIndex++
		whereConditions = append(whereConditions, fmt.Sprintf("(p.contract_status = $%d OR p.post_status = $%d)", argIndex, argIndex))
		args = append(args, filters.Status)
	}

	// Фильтр по датам (проверяем start_time или end_time)
	if filters.DateFrom != "" {
		argIndex++
		dateFrom, err := time.Parse(time.RFC3339, filters.DateFrom)
		if err == nil {
			whereConditions = append(whereConditions, fmt.Sprintf("(p.start_time >= $%d OR p.end_time >= $%d)", argIndex, argIndex))
			args = append(args, dateFrom)
		}
	}
	if filters.DateTo != "" {
		argIndex++
		dateTo, err := time.Parse(time.RFC3339, filters.DateTo)
		if err == nil {
			whereConditions = append(whereConditions, fmt.Sprintf("(p.start_time <= $%d OR p.end_time <= $%d)", argIndex, argIndex))
			args = append(args, dateTo)
		}
	}

	// Фильтр по username создателя
	if filters.AdvertiserUsername != "" && filters.AdvertiserUsername != "all" {
		argIndex++
		whereConditions = append(whereConditions, fmt.Sprintf("u.username = $%d", argIndex))
		args = append(args, filters.AdvertiserUsername)
	}

	// Фильтр по ID канала
	if filters.ChannelID != "" && filters.ChannelID != "all" {
		argIndex++
		whereConditions = append(whereConditions, fmt.Sprintf("p.channel_id::text = $%d", argIndex))
		args = append(args, filters.ChannelID)
	}

	// Сортировка
	sortBy := filters.SortBy
	if sortBy == "" {
		sortBy = "created_at"
	}
	sortOrder := filters.SortOrder
	if sortOrder == "" {
		sortOrder = "desc"
	}

	// Валидация sortBy
	allowedSortFields := map[string]bool{
		"created_at": true,
		"start_time": true,
		"end_time":   true,
		"status":     true,
		"updated_at": true,
	}
	if !allowedSortFields[sortBy] {
		sortBy = "created_at"
	}

	// Валидация sortOrder
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "desc"
	}

	orderByClause := fmt.Sprintf("p.%s %s", sortBy, strings.ToUpper(sortOrder))

	// Строим запрос
	whereClause := strings.Join(whereConditions, " AND ")

	query := fmt.Sprintf(`
		SELECT 
			p.id,
			p.advertiser_id,
			COALESCE(u.username, '') as advertiser_username,
			p.channel_id,
			p.contract_status,
			p.post_status,
			p.start_time,
			p.end_time,
			p.price_ton,
			p.description_text,
			p.created_at,
			p.updated_at,
			CASE WHEN p.advertiser_id IN (
				SELECT DISTINCT telegram_id 
				FROM ads.user_wallets 
				WHERE wallet_address = $1 AND ban = false
			) THEN true ELSE false END as is_advertiser,
			CASE WHEN EXISTS (
				SELECT 1 FROM ads.user_channels uc 
				WHERE uc.channel_id = p.channel_id
				AND uc.telegram_id IN (
					SELECT DISTINCT telegram_id 
					FROM ads.user_wallets 
					WHERE wallet_address = $1 AND ban = false
				)
			) THEN true ELSE false END as is_channel_owner,
			COALESCE(dc.contract_address, '') as contract_address
		FROM ads.posts p
		LEFT JOIN ads.users u ON p.advertiser_id = u.telegram_id
		LEFT JOIN LATERAL (
			SELECT contract_address 
			FROM ads.deal_contracts 
			WHERE post_id = p.id 
			ORDER BY created_at DESC 
			LIMIT 1
		) dc ON true
		WHERE %s
		ORDER BY %s
	`, whereClause, orderByClause)

	rows, err := DB.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query posts: %w", err)
	}
	defer rows.Close()

	var posts []models.PostResponse

	for rows.Next() {
		var post models.PostResponse
		var startTime, endTime sql.NullTime
		var priceTon sql.NullInt64
		var description sql.NullString
		var createdAt, updatedAt time.Time
		var advertiserUsername sql.NullString
		var contractAddress sql.NullString

		var contractStatus, postStatus sql.NullString
		err := rows.Scan(
			&post.ID,
			&post.AdvertiserID,
			&advertiserUsername,
			&post.ChannelID,
			&contractStatus,
			&postStatus,
			&startTime,
			&endTime,
			&priceTon,
			&description,
			&createdAt,
			&updatedAt,
			&post.IsAdvertiser,
			&post.IsChannelOwner,
			&contractAddress,
		)
		
		post.ContractStatus = contractStatus.String
		if postStatus.Valid {
			post.PostStatus = postStatus.String
		}
		if err != nil {
			log.Printf("⚠️ Ошибка сканирования поста: %v", err)
			continue
		}

		post.CreatedAt = createdAt.Format(time.RFC3339)
		post.UpdatedAt = updatedAt.Format(time.RFC3339)

		if startTime.Valid {
			post.StartTime = startTime.Time.Format(time.RFC3339)
		}
		if endTime.Valid {
			post.EndTime = endTime.Time.Format(time.RFC3339)
		}
		if priceTon.Valid {
			post.PriceTon = priceTon.Int64
		}
		if description.Valid {
			post.Description = description.String
		}
		if advertiserUsername.Valid {
			post.AdvertiserUsername = advertiserUsername.String
		}
		if contractAddress.Valid && contractAddress.String != "" {
			post.ContractAddress = contractAddress.String
		}

		posts = append(posts, post)
	}

	log.Printf("✅ Найдено %d постов для кошелька %s", len(posts), walletAddress)

	return posts, nil
}

// CancelPost отменяет пост (может сделать рекламодатель или владелец канала)
// Работает со всеми пользователями, связанными с кошельком
func CancelPost(walletAddress string, postID int64) error {
	// Проверяем, что пользователь имеет право отменить пост (рекламодатель или владелец канала)
	// Используем подзапрос для всех пользователей кошелька
	var canCancel bool
	err := DB.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM ads.posts p
			WHERE p.id = $1 
			AND (
				p.advertiser_id IN (
					SELECT DISTINCT telegram_id 
					FROM ads.user_wallets 
					WHERE wallet_address = $2 AND ban = false
				)
				OR EXISTS (
					SELECT 1 FROM ads.user_channels uc 
					WHERE uc.channel_id = p.channel_id
					AND uc.telegram_id IN (
						SELECT DISTINCT telegram_id 
						FROM ads.user_wallets 
						WHERE wallet_address = $2 AND ban = false
					)
				)
			)
		)
	`, postID, walletAddress).Scan(&canCancel)

	if err != nil {
		return fmt.Errorf("failed to check permissions: %w", err)
	}
	if !canCancel {
		return fmt.Errorf("user does not have permission to cancel this post")
	}

	// Проверяем текущий статус и определяем новый статус
	var currentContractStatus, currentPostStatus sql.NullString
	var publishedMessageID sql.NullInt64
	err = DB.QueryRow(`
		SELECT contract_status, post_status, published_message_id
		FROM ads.posts
		WHERE id = $1
	`, postID).Scan(&currentContractStatus, &currentPostStatus, &publishedMessageID)
	if err != nil {
		return fmt.Errorf("failed to get post status: %w", err)
	}

	// Если статус поста "удален из-за инцидента" - запрещаем отмену (только модератор может решать)
	if currentPostStatus.Valid && currentPostStatus.String == "удален из-за инцидента" {
		return fmt.Errorf("пост имеет статус 'удален из-за инцидента' - отмена недоступна, требуется решение модератора")
	}

	// Определяем, кто отменяет пост (проверяем всех пользователей кошелька)
	var isAdvertiser bool
	var isChannelOwner bool
	err = DB.QueryRow(`
		SELECT 
			p.advertiser_id IN (
				SELECT DISTINCT telegram_id 
				FROM ads.user_wallets 
				WHERE wallet_address = $2 AND ban = false
			) as is_advertiser,
			EXISTS(
				SELECT 1 FROM ads.user_channels uc 
				WHERE uc.channel_id = p.channel_id
				AND uc.telegram_id IN (
					SELECT DISTINCT telegram_id 
					FROM ads.user_wallets 
					WHERE wallet_address = $2 AND ban = false
				)
			) as is_channel_owner
		FROM ads.posts p
		WHERE p.id = $1
	`, postID, walletAddress).Scan(&isAdvertiser, &isChannelOwner)
	if err != nil {
		return fmt.Errorf("failed to check user role: %w", err)
	}

	var newContractStatus, newPostStatus string
	if publishedMessageID.Valid {
		// Пост уже опубликован - удаление из канала
		if isChannelOwner {
			// Владелец канала отменяет - contract_status остается прежним, меняем только post_status
			newContractStatus = currentContractStatus.String
			newPostStatus = "удален из-за отмены со стороны владельца канала"
		} else if isAdvertiser {
			// Рекламодатель отменяет - обновляем оба статуса
			newContractStatus = "контракт отменен рекламодателем"
			newPostStatus = "удален из-за отмены со стороны рекламодателя"
		} else {
			// Другой пользователь (не должен быть, но на всякий случай)
			newContractStatus = currentContractStatus.String
			newPostStatus = "удален из-за отмены со стороны владельца канала"
		}
	} else {
		// Пост еще не опубликован - обычная отмена
		if isChannelOwner {
			newContractStatus = "контракт отменен владельцем канала"
		} else if isAdvertiser {
			newContractStatus = "контракт отменен рекламодателем"
		} else {
			newContractStatus = "контракт отменен"
		}
		newPostStatus = "" // очищаем post_status
	}

	// Обновляем статусы поста
	_, err = DB.Exec(`
		UPDATE ads.posts 
		SET contract_status = $1, 
		    post_status = CASE WHEN $2 = '' THEN NULL ELSE $2 END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $3
	`, newContractStatus, newPostStatus, postID)

	if err != nil {
		return fmt.Errorf("failed to cancel post: %w", err)
	}

	// Если пост был опубликован, нужно удалить его из канала
	// Это будет сделано в handler через вызов бота
	if publishedMessageID.Valid {
		log.Printf("⚠️ Пост %d отменен после публикации, требуется удаление из канала", postID)
		// Возвращаем специальную ошибку, чтобы handler знал, что нужно удалить пост
		return fmt.Errorf("post was published and needs deletion: %w", &PostNeedsDeletion{PostID: postID})
	}

	log.Printf("✅ Пост ID=%d отменен пользователем с кошелька %s", postID, walletAddress)
	return nil
}

// PostNeedsDeletion - специальная ошибка, указывающая что пост нужно удалить из канала
type PostNeedsDeletion struct {
	PostID int64
}

func (e *PostNeedsDeletion) Error() string {
	return fmt.Sprintf("post %d needs deletion from channel", e.PostID)
}

// ApprovePost одобряет пост (может сделать только владелец канала)
// Работает со всеми пользователями, связанными с кошельком
func ApprovePost(walletAddress string, postID int64) error {
	// Проверяем, что пользователь является владельцем канала для этого поста
	// Используем подзапрос для всех пользователей кошелька
	var isOwner bool
	err := DB.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM ads.posts p
			JOIN ads.user_channels uc ON uc.channel_id = p.channel_id
			WHERE p.id = $1 
			AND uc.telegram_id IN (
				SELECT DISTINCT telegram_id 
				FROM ads.user_wallets 
				WHERE wallet_address = $2 AND ban = false
			)
		)
	`, postID, walletAddress).Scan(&isOwner)

	if err != nil {
		return fmt.Errorf("failed to check permissions: %w", err)
	}
	if !isOwner {
		return fmt.Errorf("user is not the owner of the channel for this post")
	}

	// Обновляем статус контракта
	_, err = DB.Exec(`
		UPDATE ads.posts 
		SET contract_status = 'согласован владельцем канала', updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, postID)

	if err != nil {
		return fmt.Errorf("failed to approve post: %w", err)
	}

	log.Printf("✅ Пост ID=%d одобрен владельцем канала с кошелька %s", postID, walletAddress)
	return nil
}

// PayPost оплачивает пост (может сделать только рекламодатель, когда статус = "одобрен")
// Работает со всеми пользователями, связанными с кошельком
func PayPost(walletAddress string, postID int64) error {
	// Проверяем, что пользователь является рекламодателем и статус = "одобрен"
	// Используем подзапрос для всех пользователей кошелька
	var canPay bool
	var currentContractStatus string
	err := DB.QueryRow(`
		SELECT 
			p.advertiser_id IN (
				SELECT DISTINCT telegram_id 
				FROM ads.user_wallets 
				WHERE wallet_address = $2 AND ban = false
			) as is_advertiser,
			p.contract_status
		FROM ads.posts p
		WHERE p.id = $1
	`, postID, walletAddress).Scan(&canPay, &currentContractStatus)

	if err == sql.ErrNoRows {
		return fmt.Errorf("post not found")
	}
	if err != nil {
		return fmt.Errorf("failed to check permissions: %w", err)
	}
	if !canPay {
		return fmt.Errorf("user is not the advertiser for this post")
	}
	if currentContractStatus != "согласован владельцем канала" {
		return fmt.Errorf("post contract_status must be 'согласован владельцем канала' to pay, current status: %s", currentContractStatus)
	}

	// Обновляем статус контракта на "оплачен"
	_, err = DB.Exec(`
		UPDATE ads.posts 
		SET contract_status = 'контракт оплачен рекламодателем', updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, postID)

	if err != nil {
		return fmt.Errorf("failed to pay post: %w", err)
	}

	log.Printf("✅ Пост ID=%d оплачен рекламодателем с кошелька %s", postID, walletAddress)
	return nil
}

// ConfirmPost согласовывает пост (может сделать только владелец канала, когда статус = "оплачен")
// Работает со всеми пользователями, связанными с кошельком
func ConfirmPost(walletAddress string, postID int64) error {
	// Проверяем, что пользователь является владельцем канала и статус = "оплачен"
	// Используем подзапрос для всех пользователей кошелька
	var canConfirm bool
	var currentContractStatus string
	err := DB.QueryRow(`
		SELECT 
			EXISTS(
				SELECT 1 FROM ads.posts p
				JOIN ads.user_channels uc ON uc.channel_id = p.channel_id
				WHERE p.id = $1 
				AND uc.telegram_id IN (
					SELECT DISTINCT telegram_id 
					FROM ads.user_wallets 
					WHERE wallet_address = $2 AND ban = false
				)
			) as is_owner,
			p.contract_status
		FROM ads.posts p
		WHERE p.id = $1
	`, postID, walletAddress).Scan(&canConfirm, &currentContractStatus)

	if err == sql.ErrNoRows {
		return fmt.Errorf("post not found")
	}
	if err != nil {
		return fmt.Errorf("failed to check permissions: %w", err)
	}
	if !canConfirm {
		return fmt.Errorf("user is not the owner of the channel for this post")
	}
	if currentContractStatus != "контракт оплачен рекламодателем" {
		return fmt.Errorf("post contract_status must be 'контракт оплачен рекламодателем' to confirm, current status: %s", currentContractStatus)
	}

	// Обновляем статус контракта на "подтвержден" и поста на "ждет публикации"
	_, err = DB.Exec(`
		UPDATE ads.posts 
		SET contract_status = 'контракт подтвержден владельцем канала',
		    post_status = 'ждет публикации',
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, postID)

	if err != nil {
		return fmt.Errorf("failed to confirm post: %w", err)
	}

	log.Printf("✅ Пост ID=%d подтвержден и переведен в статус 'в ожидании' владельцем канала с кошелька %s", postID, walletAddress)
	return nil
}

// GetPostChannelID получает channel_id поста по его ID
func GetPostChannelID(postID int64) (string, error) {
	var channelID string
	err := DB.QueryRow(`
		SELECT channel_id
		FROM ads.posts
		WHERE id = $1
	`, postID).Scan(&channelID)
	if err != nil {
		return "", fmt.Errorf("failed to get post channel_id: %w", err)
	}
	return channelID, nil
}

// CheckChannelOwnerPermission проверяет, является ли пользователь владельцем канала для поста
func CheckChannelOwnerPermission(walletAddress string, postID int64) (bool, error) {
	var isOwner bool
	err := DB.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM ads.posts p
			JOIN ads.user_channels uc ON uc.channel_id = p.channel_id
			WHERE p.id = $1 
			AND uc.telegram_id IN (
				SELECT DISTINCT telegram_id 
				FROM ads.user_wallets 
				WHERE wallet_address = $2 AND ban = false
			)
		)
	`, postID, walletAddress).Scan(&isOwner)
	if err != nil {
		return false, fmt.Errorf("failed to check permissions: %w", err)
	}
	return isOwner, nil
}
