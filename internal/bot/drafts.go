package bot

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// DraftPhotoData содержит данные фото из БД
type DraftPhotoData struct {
	Name string
	Data []byte
}

// getDraftPostFromDB читает черновик поста из БД для пользователя
func (bb *BotBackend) getDraftPostFromDB(advertiserTelegramID int64) (string, []DraftPhotoData, []tgbotapi.MessageEntity, []tgbotapi.MessageEntity, error) {
	// Получаем пользователя
	if err := bb.getOrCreateUser(advertiserTelegramID, ""); err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to get user: %w", err)
	}

	// Читаем черновик из БД
	var postText string
	var entitiesJSON, captionEntitiesJSON sql.NullString

	query := `
		SELECT (post_params).post_text, entities_json, caption_entities_json
		FROM ads.drafts_posts
		WHERE advertiser_id = $1
		ORDER BY updated_at DESC
		LIMIT 1`

	err := bb.db.QueryRow(query, advertiserTelegramID).Scan(&postText, &entitiesJSON, &captionEntitiesJSON)
	if err == sql.ErrNoRows {
		return "", nil, nil, nil, fmt.Errorf("черновик не найден")
	}
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to read draft: %w", err)
	}

	// Парсим entities из JSON
	var entities []tgbotapi.MessageEntity
	var captionEntities []tgbotapi.MessageEntity

	if entitiesJSON.Valid && entitiesJSON.String != "" {
		if err := json.Unmarshal([]byte(entitiesJSON.String), &entities); err != nil {
			log.Printf("⚠️ Не удалось распарсить entities: %v", err)
		} else {
			log.Printf("📝 Загружено %d text entities из БД", len(entities))
		}
	}

	if captionEntitiesJSON.Valid && captionEntitiesJSON.String != "" {
		if err := json.Unmarshal([]byte(captionEntitiesJSON.String), &captionEntities); err != nil {
			log.Printf("⚠️ Не удалось распарсить caption entities: %v", err)
		} else {
			log.Printf("📝 Загружено %d caption entities из БД", len(captionEntities))
		}
	}

	// Читаем фото из БД
	photoList := make([]DraftPhotoData, 0)

	photoQuery := `
		SELECT
			photo.photo_name,
			photo.photo_data
		FROM (
			SELECT post_params
			FROM ads.drafts_posts
			WHERE advertiser_id = $1
			ORDER BY updated_at DESC
			LIMIT 1
		) AS latest_draft,
		LATERAL unnest((latest_draft.post_params).post_photos) AS photo`

	rows, err := bb.db.Query(photoQuery, advertiserTelegramID)
	if err != nil {
		log.Printf("⚠️ Не удалось прочитать фото из БД (пробуем альтернативный метод): %v", err)
		// Альтернативный способ
		altQuery := `
			SELECT
				(unnest((post_params).post_photos)).photo_name,
				(unnest((post_params).post_photos)).photo_data
			FROM (
				SELECT post_params
				FROM ads.drafts_posts
				WHERE advertiser_id = $1
				ORDER BY updated_at DESC
				LIMIT 1
			) AS latest_draft`

		rows, err = bb.db.Query(altQuery, advertiserTelegramID)
		if err != nil {
			log.Printf("⚠️ Альтернативный запрос тоже не сработал (пробуем fallback): %v", err)
			// Fallback: пытаемся найти фото в папке по имени из БД
			nameQuery := `
				SELECT array_to_string(array(SELECT photo_name FROM unnest((post_params).post_photos)), ',')
				FROM ads.drafts_posts
				WHERE advertiser_id = $1
				ORDER BY updated_at DESC
				LIMIT 1`
			var photoNames string
			if err := bb.db.QueryRow(nameQuery, advertiserTelegramID).Scan(&photoNames); err == nil && photoNames != "" {
				nameList := strings.Split(photoNames, ",")
				for _, name := range nameList {
					name = strings.TrimSpace(name)
					if name != "" {
						photoPath := filepath.Join(bb.photosDir, name)
						if data, err := os.ReadFile(photoPath); err == nil {
							photoList = append(photoList, DraftPhotoData{Name: name, Data: data})
							log.Printf("📸 Загружено фото из файла: %s (%d bytes)", name, len(data))
						} else {
							log.Printf("⚠️ Не удалось прочитать фото файл %s: %v", photoPath, err)
						}
					}
				}
			}
		}
	}

	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var name string
			var data []byte
			if err := rows.Scan(&name, &data); err == nil {
				if len(data) > 0 {
					photoList = append(photoList, DraftPhotoData{Name: name, Data: data})
					log.Printf("📸 Загружено фото из БД: %s (%d bytes)", name, len(data))
				} else {
					// Если данных нет в БД, пробуем прочитать из файла
					if name != "" {
						photoPath := filepath.Join(bb.photosDir, name)
						if fileData, err := os.ReadFile(photoPath); err == nil {
							photoList = append(photoList, DraftPhotoData{Name: name, Data: fileData})
							log.Printf("📸 Загружено фото из файла (БД не содержала данных): %s (%d bytes)", name, len(fileData))
						} else {
							log.Printf("⚠️ Не удалось прочитать фото файл %s: %v", photoPath, err)
						}
					}
				}
			} else {
				log.Printf("⚠️ Ошибка сканирования фото: %v", err)
			}
		}
	}

	log.Printf("📸 Загружено %d фото из БД", len(photoList))

	return postText, photoList, entities, captionEntities, nil
}

// sendDraftToUser отправляет черновик пользователю из БД
func (bb *BotBackend) sendDraftToUser(chatID int64) error {
	// Получаем черновик из БД (включая entities)
	text, photos, entities, captionEntities, err := bb.getDraftPostFromDB(chatID)
	if err != nil {
		return fmt.Errorf("failed to get draft: %w", err)
	}

	// Отправляем черновик пользователю с сохранением форматирования
	if len(photos) > 1 {
		// Медиа-группа
		media := make([]interface{}, 0, len(photos))
		for i, photo := range photos {
			photoFile := tgbotapi.FileBytes{
				Name:  photo.Name,
				Bytes: photo.Data,
			}
			photoMedia := tgbotapi.NewInputMediaPhoto(photoFile)
			if i == 0 && text != "" {
				photoMedia.Caption = text
				// Используем сохраненное форматирование
				if len(captionEntities) > 0 {
					photoMedia.CaptionEntities = captionEntities
				}
			}
			media = append(media, photoMedia)
		}
		mediaGroup := tgbotapi.NewMediaGroup(chatID, media)
		_, err = bb.bot.SendMediaGroup(mediaGroup)
		if err != nil {
			return fmt.Errorf("failed to send media group: %w", err)
		}
		log.Printf("✅ Отправлена медиа-группа (%d фото) пользователю %d", len(photos), chatID)
	} else if len(photos) == 1 {
		// Одно фото
		photoFile := tgbotapi.FileBytes{
			Name:  photos[0].Name,
			Bytes: photos[0].Data,
		}
		photoMsg := tgbotapi.NewPhoto(chatID, photoFile)
		if text != "" {
			photoMsg.Caption = text
			// Используем сохраненное форматирование
			if len(captionEntities) > 0 {
				photoMsg.CaptionEntities = captionEntities
			}
		}
		_, err = bb.bot.Send(photoMsg)
		if err != nil {
			return fmt.Errorf("failed to send photo: %w", err)
		}
		log.Printf("✅ Отправлено фото пользователю %d", chatID)
	} else if text != "" {
		// Только текст
		textMsg := tgbotapi.NewMessage(chatID, text)
		// Используем сохраненное форматирование
		if len(entities) > 0 {
			textMsg.Entities = entities
		}
		_, err = bb.bot.Send(textMsg)
		if err != nil {
			return fmt.Errorf("failed to send text: %w", err)
		}
		log.Printf("✅ Отправлен текст пользователю %d", chatID)
	} else {
		return fmt.Errorf("черновик пуст")
	}

	return nil
}
