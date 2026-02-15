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

// getPostDataFromDB получает данные поста из БД (post_params, description_text, entities)
func (bb *BotBackend) getPostDataFromDB(postID int64) (string, []DraftPhotoData, []tgbotapi.MessageEntity, []tgbotapi.MessageEntity, error) {
	// Читаем пост из БД
	var postText sql.NullString
	var postParams interface{} // post_type
	var descriptionText sql.NullString
	var entitiesJSON, captionEntitiesJSON sql.NullString

	query := `
		SELECT (post_params).post_text, post_params, description_text,
		       COALESCE(entities_json::text, '') as entities_json, 
		       COALESCE(caption_entities_json::text, '') as caption_entities_json
		FROM ads.posts
		WHERE id = $1
	`

	err := bb.db.QueryRow(query, postID).Scan(&postText, &postParams, &descriptionText, &entitiesJSON, &captionEntitiesJSON)
	if err == sql.ErrNoRows {
		return "", nil, nil, nil, fmt.Errorf("пост не найден")
	}
	if err != nil {
		return "", nil, nil, nil, fmt.Errorf("failed to read post: %w", err)
	}

	// Используем description_text если есть, иначе post_text из post_params
	finalText := ""
	if descriptionText.Valid && descriptionText.String != "" {
		finalText = descriptionText.String
	} else if postText.Valid && postText.String != "" {
		finalText = postText.String
	}

	// Парсим entities из JSON
	var entities []tgbotapi.MessageEntity
	var captionEntities []tgbotapi.MessageEntity

	if entitiesJSON.Valid && entitiesJSON.String != "" {
		if err := json.Unmarshal([]byte(entitiesJSON.String), &entities); err != nil {
			log.Printf("⚠️ Не удалось распарсить entities: %v", err)
		} else {
			log.Printf("📝 Загружено %d text entities из поста", len(entities))
		}
	}

	if captionEntitiesJSON.Valid && captionEntitiesJSON.String != "" {
		if err := json.Unmarshal([]byte(captionEntitiesJSON.String), &captionEntities); err != nil {
			log.Printf("⚠️ Не удалось распарсить caption entities: %v", err)
		} else {
			log.Printf("📝 Загружено %d caption entities из поста", len(captionEntities))
		}
	}

	// Читаем фото из post_params
	photoList := make([]DraftPhotoData, 0)

	photoQuery := `
		SELECT
			photo.photo_name,
			photo.photo_data
		FROM (
			SELECT post_params
			FROM ads.posts
			WHERE id = $1
		) AS post_data,
		LATERAL unnest((post_data.post_params).post_photos) AS photo`

	rows, err := bb.db.Query(photoQuery, postID)
	if err != nil {
		log.Printf("⚠️ Не удалось прочитать фото из БД (пробуем альтернативный метод): %v", err)
		// Альтернативный способ
		altQuery := `
			SELECT
				(unnest((post_params).post_photos)).photo_name,
				(unnest((post_params).post_photos)).photo_data
			FROM ads.posts
			WHERE id = $1`

		rows, err = bb.db.Query(altQuery, postID)
		if err != nil {
			log.Printf("⚠️ Альтернативный запрос тоже не сработал (пробуем fallback): %v", err)
			// Fallback: пытаемся найти фото в папке по имени из БД
			nameQuery := `
				SELECT array_to_string(array(SELECT photo_name FROM unnest((post_params).post_photos)), ',')
				FROM ads.posts
				WHERE id = $1`
			var photoNames string
			if err := bb.db.QueryRow(nameQuery, postID).Scan(&photoNames); err == nil && photoNames != "" {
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

	log.Printf("📸 Загружено %d фото из поста ID=%d", len(photoList), postID)

	return finalText, photoList, entities, captionEntities, nil
}

// sendPostDraftToChannelOwner отправляет черновик поста владельцам канала через бота
func (bb *BotBackend) SendPostDraftToChannelOwner(postID int64, channelID string) error {
	// Получаем информацию о посте из БД
	var contractStatus string
	var postStatus sql.NullString
	var priceTon sql.NullInt64
	var startTime, endTime sql.NullTime
	var advertiserUsername sql.NullString

	err := bb.db.QueryRow(`
		SELECT p.contract_status, p.post_status, p.price_ton, p.start_time, p.end_time,
		       COALESCE(u.username, '') as advertiser_username
		FROM ads.posts p
		LEFT JOIN ads.users u ON p.advertiser_id = u.telegram_id
		WHERE p.id = $1
	`, postID).Scan(&contractStatus, &postStatus, &priceTon, &startTime, &endTime, &advertiserUsername)
	if err != nil {
		return fmt.Errorf("failed to get post info: %w", err)
	}

	// Получаем данные поста из БД
	text, photos, entities, captionEntities, err := bb.getPostDataFromDB(postID)
	if err != nil {
		return fmt.Errorf("failed to get post data: %w", err)
	}

	// Получаем всех владельцев канала
	rows, err := bb.db.Query(`
		SELECT DISTINCT telegram_id 
		FROM ads.user_channels 
		WHERE channel_id = $1
	`, channelID)
	if err != nil {
		return fmt.Errorf("failed to get channel owners: %w", err)
	}
	defer rows.Close()

	var ownerIDs []int64
	for rows.Next() {
		var telegramID int64
		if err := rows.Scan(&telegramID); err != nil {
			log.Printf("⚠️ Ошибка сканирования владельца канала: %v", err)
			continue
		}
		ownerIDs = append(ownerIDs, telegramID)
	}

	if len(ownerIDs) == 0 {
		return fmt.Errorf("владельцы канала не найдены")
	}

	// Формируем информацию о посте
	priceStr := "Не указано"
	if priceTon.Valid {
		priceStr = fmt.Sprintf("%.4f TON", float64(priceTon.Int64)/1000000000)
	}

	startTimeStr := "Не указано"
	if startTime.Valid {
		startTimeStr = startTime.Time.Format("02.01.2006 15:04")
	}

	endTimeStr := "Не указано"
	if endTime.Valid {
		endTimeStr = endTime.Time.Format("02.01.2006 15:04")
	}

	advertiserStr := "Не указано"
	if advertiserUsername.Valid && advertiserUsername.String != "" {
		advertiserStr = "@" + advertiserUsername.String
	}

	infoText := fmt.Sprintf("📋 <b>Информация о посте #%d</b>\n\n", postID)
	infoText += fmt.Sprintf("📺 Канал: %s\n", channelID)
	infoText += fmt.Sprintf("👤 Рекламодатель: %s\n", advertiserStr)
	infoText += fmt.Sprintf("💰 Цена: %s\n", priceStr)
	infoText += fmt.Sprintf("📅 Начало публикации: %s\n", startTimeStr)
	infoText += fmt.Sprintf("📅 Окончание публикации: %s\n", endTimeStr)
	statusDisplay := contractStatus
	if postStatus.Valid && postStatus.String != "" {
		statusDisplay += " / " + postStatus.String
	}
	infoText += fmt.Sprintf("📊 Статус контракта: %s\n", contractStatus)
	if postStatus.Valid && postStatus.String != "" {
		infoText += fmt.Sprintf("📊 Статус поста: %s\n", postStatus.String)
	}
	infoText += "\n"
	infoText += "━━━━━━━━━━━━━━━━━━━━\n"
	infoText += "<b>Черновик поста:</b>\n\n"

	// Отправляем пост каждому владельцу канала
	for _, ownerID := range ownerIDs {
		// Сначала отправляем информацию о посте
		infoMsg := tgbotapi.NewMessage(ownerID, infoText)
		infoMsg.ParseMode = "HTML"
		_, err = bb.bot.Send(infoMsg)
		if err != nil {
			log.Printf("⚠️ Не удалось отправить информацию о посте владельцу канала %d: %v", ownerID, err)
		}

		// Затем отправляем сам пост
		err = bb.sendPostToUser(ownerID, text, photos, entities, captionEntities)
		if err != nil {
			log.Printf("⚠️ Не удалось отправить пост владельцу канала %d: %v", ownerID, err)
			// Продолжаем отправку другим владельцам
			continue
		}
		log.Printf("✅ Пост ID=%d отправлен владельцу канала %d", postID, ownerID)
	}

	return nil
}

// sendPostToUser отправляет пост пользователю с сохранением форматирования
func (bb *BotBackend) sendPostToUser(chatID int64, text string, photos []DraftPhotoData, entities []tgbotapi.MessageEntity, captionEntities []tgbotapi.MessageEntity) error {
	// Отправляем пост пользователю с сохранением форматирования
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
		_, err := bb.bot.SendMediaGroup(mediaGroup)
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
		_, err := bb.bot.Send(photoMsg)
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
		_, err := bb.bot.Send(textMsg)
		if err != nil {
			return fmt.Errorf("failed to send text: %w", err)
		}
		log.Printf("✅ Отправлен текст пользователю %d", chatID)
	} else {
		return fmt.Errorf("пост пуст")
	}

	return nil
}
