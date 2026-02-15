package database

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"

	"ad_market/internal/models"
)

// GetDraftsByWalletAddress получает черновики постов по адресу кошелька
// Возвращает черновики от всех Telegram аккаунтов, связанных с данным кошельком
func GetDraftsByWalletAddress(walletAddress string) ([]models.DraftPostResponse, error) {
	log.Printf("📋 Запрос черновиков для кошелька: %s", walletAddress)

	// Сначала проверяем, есть ли связи в user_wallets
	checkQuery := `SELECT COUNT(*) FROM ads.user_wallets WHERE wallet_address = $1 AND ban = false`
	var count int
	err := DB.QueryRow(checkQuery, walletAddress).Scan(&count)
	if err != nil {
		log.Printf("⚠️ Ошибка при проверке связей: %v", err)
	} else {
		log.Printf("🔍 Найдено %d связей в user_wallets для адреса %s", count, walletAddress)
	}

	// Получаем черновики для всех пользователей, связанных с данным кошельком
	// Используем подзапрос для получения всех telegram_id, связанных с кошельком
	query := `
		SELECT 
			dp.id,
			(dp.post_params).post_text,
			dp.entities_json,
			dp.caption_entities_json,
			dp.created_at,
			dp.updated_at,
			dp.advertiser_id,
			COALESCE(u.username, '') as username
		FROM ads.drafts_posts dp
		LEFT JOIN ads.users u ON dp.advertiser_id = u.telegram_id
		WHERE dp.advertiser_id IN (
			SELECT DISTINCT telegram_id 
			FROM ads.user_wallets 
			WHERE wallet_address = $1 AND ban = false
		)
		ORDER BY dp.updated_at DESC
	`
	
	log.Printf("🔍 Выполняем запрос черновиков с адресом: %s", walletAddress)
	rows, err := DB.Query(query, walletAddress)
	if err != nil {
		return nil, fmt.Errorf("failed to query drafts: %w", err)
	}
	defer rows.Close()

	var drafts []models.DraftPostResponse

	for rows.Next() {
		var draft models.DraftPostResponse
		var entitiesJSON, captionEntitiesJSON sql.NullString
		var createdAt, updatedAt sql.NullTime
		var username sql.NullString

		err := rows.Scan(
			&draft.ID,
			&draft.Text,
			&entitiesJSON,
			&captionEntitiesJSON,
			&createdAt,
			&updatedAt,
			&draft.TelegramID,
			&username,
		)
		if err != nil {
			log.Printf("⚠️ Ошибка сканирования черновика: %v", err)
			continue
		}

		// Форматируем даты в ISO 8601 формат
		if createdAt.Valid {
			draft.CreatedAt = createdAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		if updatedAt.Valid {
			draft.UpdatedAt = updatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}

		// Сохраняем username
		if username.Valid {
			draft.Username = username.String
		}

		// Парсим entities из JSON (используем caption_entities, так как они применяются к подписи фото)
		// Если есть caption_entities, используем их, иначе entities
		if captionEntitiesJSON.Valid && captionEntitiesJSON.String != "" {
			var captionEntities []models.MessageEntity
			if err := json.Unmarshal([]byte(captionEntitiesJSON.String), &captionEntities); err != nil {
				log.Printf("⚠️ Не удалось распарсить caption entities: %v", err)
			} else {
				draft.Entities = captionEntities
			}
		} else if entitiesJSON.Valid && entitiesJSON.String != "" {
			var entities []models.MessageEntity
			if err := json.Unmarshal([]byte(entitiesJSON.String), &entities); err != nil {
				log.Printf("⚠️ Не удалось распарсить entities: %v", err)
			} else {
				draft.Entities = entities
			}
		}

		// Получаем фото для этого черновика
		photos, err := getDraftPhotos(draft.ID)
		if err != nil {
			log.Printf("⚠️ Ошибка при получении фото для черновика %d: %v", draft.ID, err)
		} else {
			draft.Photos = photos
		}

		drafts = append(drafts, draft)
	}

	log.Printf("✅ Найдено %d черновиков для кошелька %s", len(drafts), walletAddress)

	return drafts, nil
}

// getDraftPhotos получает фото для черновика
func getDraftPhotos(draftID int64) ([]models.PhotoInfo, error) {
	photoQuery := `
		SELECT
			photo.photo_name,
			photo.photo_data
		FROM (
			SELECT post_params
			FROM ads.drafts_posts
			WHERE id = $1
		) AS draft,
		LATERAL unnest((draft.post_params).post_photos) AS photo`

	rows, err := DB.Query(photoQuery, draftID)
	if err != nil {
		// Пробуем альтернативный способ
		altQuery := `
			SELECT
				(unnest((post_params).post_photos)).photo_name,
				(unnest((post_params).post_photos)).photo_data
			FROM ads.drafts_posts
			WHERE id = $1`

		rows, err = DB.Query(altQuery, draftID)
		if err != nil {
			return nil, fmt.Errorf("failed to query photos: %w", err)
		}
	}

	defer rows.Close()

	var photos []models.PhotoInfo

	for rows.Next() {
		var name string
		var data []byte

		if err := rows.Scan(&name, &data); err != nil {
			log.Printf("⚠️ Ошибка сканирования фото: %v", err)
			continue
		}

		// Кодируем фото в base64
		photoInfo := models.PhotoInfo{
			Name: name,
			Data: base64.StdEncoding.EncodeToString(data),
		}

		photos = append(photos, photoInfo)
	}

	return photos, nil
}
