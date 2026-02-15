package bot

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// PostData содержит данные поста для публикации
type PostData struct {
	PostID       int64
	ChannelID    string
	Text         string
	Photos       []DraftPhotoData
	Entities     []tgbotapi.MessageEntity
	CaptionEntities []tgbotapi.MessageEntity
}

// PublishPost публикует пост в канал
func (bb *BotBackend) PublishPost(postID int64) error {
	// Проверяем, не был ли пост уже опубликован
	var existingPublishedID sql.NullInt64
	err := bb.db.QueryRow(`SELECT published_message_id FROM ads.posts WHERE id = $1`, postID).Scan(&existingPublishedID)
	if err != nil {
		return fmt.Errorf("failed to check if post is already published: %w", err)
	}
	
	if existingPublishedID.Valid {
		log.Printf("ℹ️ Пост %d уже опубликован (message_id=%d), пропускаем", postID, existingPublishedID.Int64)
		return nil // Пост уже опубликован - это нормально, не ошибка
	}

	// Получаем данные поста из БД
	var channelID string
	var postParams interface{}
	var descriptionText sql.NullString
	var entitiesJSON, captionEntitiesJSON sql.NullString

	err = bb.db.QueryRow(`
		SELECT channel_id, post_params, description_text,
		       COALESCE(entities_json::text, '') as entities_json,
		       COALESCE(caption_entities_json::text, '') as caption_entities_json
		FROM ads.posts
		WHERE id = $1
	`, postID).Scan(&channelID, &postParams, &descriptionText, &entitiesJSON, &captionEntitiesJSON)
	if err != nil {
		return fmt.Errorf("failed to get post data: %w", err)
	}

	// Парсим entities из JSON
	var entities []tgbotapi.MessageEntity
	var captionEntities []tgbotapi.MessageEntity

	if entitiesJSON.Valid && entitiesJSON.String != "" {
		if err := json.Unmarshal([]byte(entitiesJSON.String), &entities); err != nil {
			log.Printf("⚠️ Не удалось распарсить entities: %v", err)
		} else {
			log.Printf("📝 Загружено %d text entities для публикации", len(entities))
		}
	}

	if captionEntitiesJSON.Valid && captionEntitiesJSON.String != "" {
		if err := json.Unmarshal([]byte(captionEntitiesJSON.String), &captionEntities); err != nil {
			log.Printf("⚠️ Не удалось распарсить caption entities: %v", err)
		} else {
			log.Printf("📝 Загружено %d caption entities для публикации", len(captionEntities))
		}
	}

	// Парсим post_params для получения текста и фото
	// post_params имеет тип post_type (post_text TEXT, post_photos post_photo_type[])
	var postText string
	var photos []DraftPhotoData

	// Извлекаем текст из post_params
	textQuery := `SELECT (post_params).post_text FROM ads.posts WHERE id = $1`
	err = bb.db.QueryRow(textQuery, postID).Scan(&postText)
	if err != nil {
		log.Printf("⚠️ Ошибка получения текста поста: %v", err)
	}

	// Если есть описание, добавляем его к тексту
	// ВАЖНО: При добавлении description_text нужно пересчитать offsets для entities
	if descriptionText.Valid && descriptionText.String != "" {
		if postText != "" {
			originalTextLength := len(postText)
			descriptionLength := len(descriptionText.String)
			
			postText = postText + "\n\n" + descriptionText.String
			
			// Описание добавляется после текста, поэтому offsets в entities остаются валидными
			// caption entities применяются к caption, который содержит postText + description
			// offsets остаются корректными, так как description добавляется в конец
			log.Printf("📝 Добавлено описание (%d символов) к тексту (%d символов)", descriptionLength, originalTextLength)
		} else {
			postText = descriptionText.String
			// Если был только description, entities не применяются (они были для post_text, которого нет)
			entities = nil
			captionEntities = nil
			log.Printf("📝 Используется только описание, entities отключены")
		}
	}

	// Получаем фото из post_params
	photoQuery := `
		SELECT
			photo.photo_name,
			photo.photo_data
		FROM (
			SELECT post_params
			FROM ads.posts
			WHERE id = $1
		) AS post,
		LATERAL unnest((post.post_params).post_photos) AS photo`

	rows, err := bb.db.Query(photoQuery, postID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var name string
			var data []byte
			if err := rows.Scan(&name, &data); err == nil && len(data) > 0 {
				photos = append(photos, DraftPhotoData{Name: name, Data: data})
			}
		}
	}

	// Конвертируем channel_id в int64
	channelIDInt, err := strconv.ParseInt(channelID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid channel_id format: %w", err)
	}

	// Публикуем пост в канал
	var publishedMessageID int
	var publishedMessageIDs []int // Для медиа-групп
	if len(photos) > 1 {
		// Медиа-группа
		media := make([]interface{}, 0, len(photos))
		for i, photo := range photos {
			photoFile := tgbotapi.FileBytes{
				Name:  photo.Name,
				Bytes: photo.Data,
			}
			photoMedia := tgbotapi.NewInputMediaPhoto(photoFile)
			if i == 0 && postText != "" {
				photoMedia.Caption = postText
				// Применяем caption entities к первому фото
				if len(captionEntities) > 0 {
					photoMedia.CaptionEntities = captionEntities
				}
			}
			media = append(media, photoMedia)
		}
		mediaGroup := tgbotapi.NewMediaGroup(channelIDInt, media)
		messages, err := bb.bot.SendMediaGroup(mediaGroup)
		if err != nil {
			return fmt.Errorf("failed to publish media group: %w", err)
		}
		// Сохраняем все message_id из медиа-группы
		if len(messages) == 0 {
			return fmt.Errorf("media group sent but no messages returned")
		}
		publishedMessageIDs = make([]int, 0, len(messages))
		for _, msg := range messages {
			if msg.MessageID == 0 {
				log.Printf("⚠️ Получено сообщение с message_id=0 в медиа-группе")
				continue
			}
			publishedMessageIDs = append(publishedMessageIDs, msg.MessageID)
		}
		if len(publishedMessageIDs) == 0 {
			return fmt.Errorf("no valid message IDs in media group response")
		}
		publishedMessageID = publishedMessageIDs[0] // Берем первый валидный message_id
		log.Printf("✅ Опубликована медиа-группа (%d фото) в канал %s (post_id=%d, message_ids: %v, entities: %d)", len(photos), channelID, postID, publishedMessageIDs, len(captionEntities))
	} else if len(photos) == 1 {
		// Одно фото
		photoFile := tgbotapi.FileBytes{
			Name:  photos[0].Name,
			Bytes: photos[0].Data,
		}
		photoMsg := tgbotapi.NewPhoto(channelIDInt, photoFile)
		if postText != "" {
			photoMsg.Caption = postText
			// Применяем caption entities
			if len(captionEntities) > 0 {
				photoMsg.CaptionEntities = captionEntities
			}
		}
		msg, err := bb.bot.Send(photoMsg)
		if err != nil {
			return fmt.Errorf("failed to publish photo: %w", err)
		}
		publishedMessageID = msg.MessageID
		publishedMessageIDs = []int{publishedMessageID}
		log.Printf("✅ Опубликовано фото в канал %s (post_id=%d, entities: %d)", channelID, postID, len(captionEntities))
	} else if postText != "" {
		// Только текст
		textMsg := tgbotapi.NewMessage(channelIDInt, postText)
		// Применяем entities к тексту
		if len(entities) > 0 {
			textMsg.Entities = entities
		}
		msg, err := bb.bot.Send(textMsg)
		if err != nil {
			return fmt.Errorf("failed to publish text: %w", err)
		}
		publishedMessageID = msg.MessageID
		publishedMessageIDs = []int{publishedMessageID}
		log.Printf("✅ Опубликован текст в канал %s (post_id=%d, entities: %d)", channelID, postID, len(entities))
	} else {
		return fmt.Errorf("post is empty")
	}

	// Сохраняем published_message_id и published_message_ids в БД
	var messageIDsJSON string
	if len(publishedMessageIDs) > 0 {
		messageIDsJSONBytes, err := json.Marshal(publishedMessageIDs)
		if err != nil {
			log.Printf("⚠️ Ошибка сериализации message_ids: %v", err)
		} else {
			messageIDsJSON = string(messageIDsJSONBytes)
		}
	} else {
		log.Printf("⚠️ Нет message_ids для сохранения (post_id=%d)", postID)
		return fmt.Errorf("no message IDs to save")
	}

	// Проверяем, что publishedMessageID валиден
	if publishedMessageID == 0 {
		log.Printf("⚠️ publishedMessageID равен 0 (post_id=%d)", postID)
		return fmt.Errorf("invalid published message ID")
	}

	// Сохраняем published_message_id (для обратной совместимости) и published_message_ids
	// Используем транзакцию для атомарности
	tx, err := bb.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Проверяем еще раз, что пост не был опубликован (double-check)
	var checkPublishedID sql.NullInt64
	err = tx.QueryRow(`SELECT published_message_id FROM ads.posts WHERE id = $1 FOR UPDATE`, postID).Scan(&checkPublishedID)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("failed to check post status in transaction: %w", err)
	}

	if checkPublishedID.Valid {
		tx.Rollback()
		log.Printf("ℹ️ Пост %d уже был опубликован в транзакции (message_id=%d), откатываем публикацию", postID, checkPublishedID.Int64)
		// Удаляем уже отправленные сообщения, так как они были отправлены по ошибке
		// Это может произойти при race condition
		for _, msgID := range publishedMessageIDs {
			deleteMsg := tgbotapi.NewDeleteMessage(channelIDInt, msgID)
			bb.bot.Request(deleteMsg) // Игнорируем ошибки удаления
		}
		return nil // Пост уже опубликован - это нормально
	}

	// Сохраняем published_message_id и published_message_ids, обновляем статус поста
	result, err := tx.Exec(`
		UPDATE ads.posts 
		SET published_message_id = $1, 
		    published_message_ids = $2,
		    post_status = 'опубликован', 
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $3
	`, publishedMessageID, messageIDsJSON, postID)
	if err != nil {
		tx.Rollback()
		log.Printf("⚠️ Ошибка сохранения published_message_id: %v", err)
		// Удаляем уже отправленные сообщения
		for _, msgID := range publishedMessageIDs {
			deleteMsg := tgbotapi.NewDeleteMessage(channelIDInt, msgID)
			bb.bot.Request(deleteMsg)
		}
		return fmt.Errorf("failed to save published message IDs: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	
	if rowsAffected == 0 {
		tx.Rollback()
		log.Printf("⚠️ Пост %d не был обновлен (rows affected: %d)", postID, rowsAffected)
		// Удаляем уже отправленные сообщения
		for _, msgID := range publishedMessageIDs {
			deleteMsg := tgbotapi.NewDeleteMessage(channelIDInt, msgID)
			bb.bot.Request(deleteMsg)
		}
		return fmt.Errorf("post was not updated")
	}

	// Коммитим транзакцию
	if err := tx.Commit(); err != nil {
		log.Printf("⚠️ Ошибка коммита транзакции: %v", err)
		// Удаляем уже отправленные сообщения
		for _, msgID := range publishedMessageIDs {
			deleteMsg := tgbotapi.NewDeleteMessage(channelIDInt, msgID)
			bb.bot.Request(deleteMsg)
		}
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	log.Printf("✅ Сохранены message_ids для поста %d: %v", postID, publishedMessageIDs)
	return nil
}

// DeletePost удаляет пост из канала
func (bb *BotBackend) DeletePost(postID int64) error {
	// Получаем channel_id, published_message_id и published_message_ids из БД
	var channelID string
	var publishedMessageID sql.NullInt64
	var publishedMessageIDsJSON sql.NullString

	err := bb.db.QueryRow(`
		SELECT channel_id, published_message_id, COALESCE(published_message_ids, '') as published_message_ids
		FROM ads.posts
		WHERE id = $1
	`, postID).Scan(&channelID, &publishedMessageID, &publishedMessageIDsJSON)
	if err != nil {
		return fmt.Errorf("failed to get post data: %w", err)
	}

	if !publishedMessageID.Valid {
		return fmt.Errorf("post was not published (no message_id)")
	}

	// Конвертируем channel_id в int64
	channelIDInt, err := strconv.ParseInt(channelID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid channel_id format: %w", err)
	}

	// Проверяем текущий статус поста перед удалением
	var currentContractStatus, currentPostStatus sql.NullString
	err = bb.db.QueryRow(`SELECT contract_status, post_status FROM ads.posts WHERE id = $1`, postID).Scan(&currentContractStatus, &currentPostStatus)
	if err != nil {
		return fmt.Errorf("failed to get post status: %w", err)
	}
	
	// Проверяем, успешно ли завершен контракт - в этом случае не устанавливаем "удален из-за инцидента"
	isSuccessfullyCompleted := currentContractStatus.Valid && 
		(currentContractStatus.String == "контракт успешно закрыт" || 
		 currentContractStatus.String == "инцидент закрыт")
	
	// Если статус уже установлен в "завершил публикацию", не перезаписываем его на "удален из-за инцидента"
	alreadyCompleted := currentPostStatus.Valid && currentPostStatus.String == "завершил публикацию"

	// Проверяем, был ли пост отменен после публикации
	isCancelledAfterPublication := false
	if currentPostStatus.Valid {
		isCancelledAfterPublication = currentPostStatus.String == "удален из-за отмены со стороны владельца канала" ||
			currentPostStatus.String == "удален из-за отмены со стороны рекламодателя"
	}
	
	// Также проверяем contract_status для обратной совместимости
	isCancelled := strings.Contains(currentContractStatus.String, "отменен") || isCancelledAfterPublication

	// Получаем все message_id для удаления
	var messageIDsToDelete []int
	if publishedMessageIDsJSON.Valid && publishedMessageIDsJSON.String != "" {
		// Парсим JSON массив message_id
		var ids []int
		if err := json.Unmarshal([]byte(publishedMessageIDsJSON.String), &ids); err == nil && len(ids) > 0 {
			messageIDsToDelete = ids
			log.Printf("📋 Загружено %d message_ids для удаления из JSON", len(ids))
		} else {
			// Если не удалось распарсить или массив пуст, используем единственный published_message_id
			log.Printf("⚠️ Не удалось распарсить published_message_ids JSON: %v, используем единственный message_id", err)
			messageIDsToDelete = []int{int(publishedMessageID.Int64)}
		}
	} else {
		// Если published_message_ids не сохранен, используем единственный published_message_id
		log.Printf("ℹ️ published_message_ids не найден, используем единственный message_id: %d", publishedMessageID.Int64)
		messageIDsToDelete = []int{int(publishedMessageID.Int64)}
	}

	if len(messageIDsToDelete) == 0 {
		return fmt.Errorf("no message IDs to delete")
	}

	// Удаляем все сообщения из канала
	var deleteErrors []string
	var deletedCount int
	for _, msgID := range messageIDsToDelete {
		deleteMsg := tgbotapi.NewDeleteMessage(channelIDInt, msgID)
		_, err = bb.bot.Request(deleteMsg)
		if err != nil {
			// Проверяем, не был ли пост уже удален или изменен
			if strings.Contains(err.Error(), "message to delete not found") || 
			   strings.Contains(err.Error(), "message can't be deleted") ||
			   strings.Contains(err.Error(), "chat not found") ||
			   strings.Contains(err.Error(), "not enough rights") {
				deleteErrors = append(deleteErrors, fmt.Sprintf("message %d: %v", msgID, err))
				continue
			}
			deleteErrors = append(deleteErrors, fmt.Sprintf("message %d: %v", msgID, err))
			continue
		}
		deletedCount++
		log.Printf("✅ Удалено сообщение %d из канала %s (post_id=%d)", msgID, channelID, postID)
	}

	// Если не удалось удалить ни одно сообщение
	if deletedCount == 0 && len(deleteErrors) > 0 {
		// Если контракт успешно завершен или статус уже "завершил публикацию", не устанавливаем "удален из-за инцидента"
		if !isSuccessfullyCompleted && !alreadyCompleted {
			_, updateErr := bb.db.Exec(`
				UPDATE ads.posts 
				SET post_status = 'удален из-за инцидента', updated_at = CURRENT_TIMESTAMP
				WHERE id = $1
			`, postID)
			if updateErr != nil {
				log.Printf("⚠️ Ошибка обновления статуса: %v", updateErr)
			}
		} else {
			log.Printf("ℹ️ Контракт успешно завершен или статус уже 'завершил публикацию', не устанавливаем 'удален из-за инцидента' при ошибках удаления")
		}
		return fmt.Errorf("failed to delete all messages: %v", deleteErrors)
	}

	// Если удалили хотя бы одно сообщение, но не все
	if deletedCount > 0 && deletedCount < len(messageIDsToDelete) {
		log.Printf("⚠️ Удалено только %d из %d сообщений поста %d", deletedCount, len(messageIDsToDelete), postID)
		// Если контракт успешно завершен или статус уже "завершил публикацию", не устанавливаем "удален из-за инцидента"
		if !isSuccessfullyCompleted && !alreadyCompleted {
			_, updateErr := bb.db.Exec(`
				UPDATE ads.posts 
				SET post_status = 'удален из-за инцидента', updated_at = CURRENT_TIMESTAMP
				WHERE id = $1
			`, postID)
			if updateErr != nil {
				log.Printf("⚠️ Ошибка обновления статуса: %v", updateErr)
			}
		} else {
			log.Printf("ℹ️ Контракт успешно завершен или статус уже 'завершил публикацию', не устанавливаем 'удален из-за инцидента' при частичном удалении")
		}
	}

	// Меняем статус поста на "завершил публикацию" только если пост не был отменен и все сообщения удалены
	// Или если контракт успешно завершен (даже если были ошибки удаления - сообщения могли быть уже удалены)
	// Но только если статус еще не установлен в "завершил публикацию"
	if ((!isCancelled && deletedCount == len(messageIDsToDelete)) || isSuccessfullyCompleted) && 
		(!currentPostStatus.Valid || currentPostStatus.String != "завершил публикацию") {
		_, err = bb.db.Exec(`
			UPDATE ads.posts 
			SET post_status = 'завершил публикацию', updated_at = CURRENT_TIMESTAMP
			WHERE id = $1
		`, postID)
		if err != nil {
			log.Printf("⚠️ Ошибка обновления статуса: %v", err)
		} else {
			log.Printf("✅ Статус поста ID=%d установлен в 'завершил публикацию'", postID)
		}
	} else if isCancelledAfterPublication {
		// Пост был отменен после публикации - статус уже установлен в CancelPost, не меняем его
		log.Printf("✅ Отмененный после публикации пост %d удален из канала, статус сохранен: contract=%s, post=%s", postID, currentContractStatus.String, func() string {
			if currentPostStatus.Valid {
				return currentPostStatus.String
			}
			return "NULL"
		}())
	} else if isCancelled {
		// Пост был отменен до публикации (не должно быть здесь, но на всякий случай)
		log.Printf("✅ Отмененный пост %d удален из канала, статус сохранен: contract=%s", postID, currentContractStatus.String)
	}

	log.Printf("✅ Пост ID=%d удален из канала %s (удалено %d/%d сообщений)", postID, channelID, deletedCount, len(messageIDsToDelete))
	return nil
}

// CheckPostExists проверяет, существует ли пост в канале (не был ли изменен или удален)
func (bb *BotBackend) CheckPostExists(postID int64) (bool, error) {
	var channelID string
	var publishedMessageID sql.NullInt64

	err := bb.db.QueryRow(`
		SELECT channel_id, published_message_id
		FROM ads.posts
		WHERE id = $1
	`, postID).Scan(&channelID, &publishedMessageID)
	if err != nil {
		return false, fmt.Errorf("failed to get post data: %w", err)
	}

	if !publishedMessageID.Valid {
		return false, nil // Пост не был опубликован
	}

	channelIDInt, err := strconv.ParseInt(channelID, 10, 64)
	if err != nil {
		return false, fmt.Errorf("invalid channel_id format: %w", err)
	}

	// Пытаемся проверить доступ к каналу через GetChatMember
	_, err = bb.bot.GetChatMember(tgbotapi.GetChatMemberConfig{
		ChatConfigWithUser: tgbotapi.ChatConfigWithUser{
			ChatID: channelIDInt,
			UserID:  bb.bot.Self.ID,
		},
	})
	if err != nil {
		// Канал недоступен или бот удален
		return false, fmt.Errorf("channel not accessible: %w", err)
	}

	// Если канал доступен, считаем что сообщение существует
	// Более точная проверка будет при попытке удаления
	return true, nil
}
