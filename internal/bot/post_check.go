package bot

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// CheckPostForIncidents проверяет, был ли пост изменен или удален владельцем канала вручную
func (bb *BotBackend) CheckPostForIncidents(postID int64) error {
	// Получаем данные поста из БД
	var channelID string
	var publishedMessageID sql.NullInt64
	var publishedMessageIDsJSON sql.NullString
	var postText string
	var descriptionText sql.NullString
	var endTime sql.NullTime
	var captionEntitiesJSON sql.NullString
	var postParams interface{}

	err := bb.db.QueryRow(`
		SELECT channel_id, published_message_id, COALESCE(published_message_ids, '') as published_message_ids,
		       (post_params).post_text, description_text, end_time,
		       COALESCE(caption_entities_json::text, '') as caption_entities_json, post_params
		FROM ads.posts
		WHERE id = $1
	`, postID).Scan(&channelID, &publishedMessageID, &publishedMessageIDsJSON, &postText, &descriptionText, &endTime, &captionEntitiesJSON, &postParams)
	if err != nil {
		return fmt.Errorf("failed to get post data: %w", err)
	}

	if !publishedMessageID.Valid {
		return nil // Пост не был опубликован, нечего проверять
	}

	// Конвертируем channel_id в int64
	channelIDInt, err := strconv.ParseInt(channelID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid channel_id format: %w", err)
	}

	// Получаем все message_id для проверки
	var messageIDsToCheck []int
	if publishedMessageIDsJSON.Valid && publishedMessageIDsJSON.String != "" {
		var ids []int
		if err := json.Unmarshal([]byte(publishedMessageIDsJSON.String), &ids); err == nil && len(ids) > 0 {
			messageIDsToCheck = ids
		} else {
			messageIDsToCheck = []int{int(publishedMessageID.Int64)}
		}
	} else {
		messageIDsToCheck = []int{int(publishedMessageID.Int64)}
	}

	// Формируем полный текст для caption (postText + description)
	var fullCaptionText string
	if descriptionText.Valid && descriptionText.String != "" {
		if postText != "" {
			fullCaptionText = postText + "\n\n" + descriptionText.String
		} else {
			fullCaptionText = descriptionText.String
		}
	} else {
		fullCaptionText = postText
	}

	// Парсим caption entities из JSON
	var captionEntities []tgbotapi.MessageEntity
	if captionEntitiesJSON.Valid && captionEntitiesJSON.String != "" {
		if err := json.Unmarshal([]byte(captionEntitiesJSON.String), &captionEntities); err != nil {
			log.Printf("⚠️ Не удалось распарсить caption entities для проверки: %v", err)
		}
	}

	// Проверяем каждое сообщение
	var messagesNotFound []int
	var messagesModified bool

	// Для медиа-групп: первое сообщение имеет caption, остальные - нет
	isMediaGroup := len(messageIDsToCheck) > 1

	log.Printf("🔍 Проверка поста %d на инциденты: медиа-группа=%v, сообщений=%d, caption='%s'", postID, isMediaGroup, len(messageIDsToCheck), fullCaptionText)

	for i, msgID := range messageIDsToCheck {
		isFirstMessage := i == 0
		hasCaption := isFirstMessage && fullCaptionText != ""

		if hasCaption {
			// Для первого сообщения медиа-группы или единственного сообщения с caption
			// Проверяем через редактирование caption
			editCaption := tgbotapi.NewEditMessageCaption(channelIDInt, msgID, fullCaptionText)
			// Применяем caption entities для корректного сравнения
			if len(captionEntities) > 0 {
				editCaption.CaptionEntities = captionEntities
			}
			_, err := bb.bot.Request(editCaption)
			if err != nil {
				errStr := err.Error()
				if strings.Contains(errStr, "message to edit not found") || strings.Contains(errStr, "MESSAGE_ID_INVALID") {
					messagesNotFound = append(messagesNotFound, msgID)
					log.Printf("🚨 Сообщение %d поста %d не найдено (удалено)", msgID, postID)
				} else if strings.Contains(errStr, "message is not modified") {
					// Сообщение существует и не изменено - это нормально
					log.Printf("✓ Сообщение %d поста %d существует и не изменено", msgID, postID)
					continue
				} else if strings.Contains(errStr, "message can't be edited") {
					messagesModified = true
					log.Printf("🚨 Сообщение %d поста %d не может быть отредактировано (возможно изменено)", msgID, postID)
				} else {
					// Другая ошибка - логируем, но не считаем инцидентом
					log.Printf("⚠️ Ошибка при проверке caption сообщения %d поста %d: %v", msgID, postID, err)
				}
			} else {
				// Редактирование прошло успешно - это означает, что текст был изменен владельцем канала
				// и мы вернули его к оригиналу. Это инцидент.
				messagesModified = true
				log.Printf("🚨 Сообщение %d поста %d было изменено владельцем канала (отредактировано обратно к оригиналу)", msgID, postID)
			}
		} else if fullCaptionText != "" && !isMediaGroup {
			// Для текстовых сообщений (не медиа-группа) пытаемся отредактировать текст
			editMsg := tgbotapi.NewEditMessageText(channelIDInt, msgID, fullCaptionText)
			_, err := bb.bot.Request(editMsg)
			if err != nil {
				errStr := err.Error()
				if strings.Contains(errStr, "message to edit not found") || strings.Contains(errStr, "MESSAGE_ID_INVALID") {
					messagesNotFound = append(messagesNotFound, msgID)
					log.Printf("🚨 Сообщение %d поста %d не найдено (удалено)", msgID, postID)
				} else if strings.Contains(errStr, "message is not modified") {
					// Сообщение существует и не изменено - это нормально
					continue
				} else if strings.Contains(errStr, "message can't be edited") {
					messagesModified = true
					log.Printf("⚠️ Сообщение %d поста %d не может быть отредактировано (возможно изменено)", msgID, postID)
				} else {
					log.Printf("⚠️ Ошибка при проверке сообщения %d поста %d: %v", msgID, postID, err)
				}
			} else {
				// Редактирование прошло успешно - это означает, что текст был изменен владельцем канала
				// и мы вернули его к оригиналу. Это инцидент.
				messagesModified = true
				log.Printf("🚨 Сообщение %d поста %d было изменено владельцем канала (отредактировано обратно к оригиналу)", msgID, postID)
			}
		} else {
			// Для сообщений без caption (второе и последующие в медиа-группе или фото без текста)
			// Проверяем существование через попытку редактирования caption
			// Если получим "there is no text" - это нормально, сообщение существует и не имеет caption
			editCaption := tgbotapi.NewEditMessageCaption(channelIDInt, msgID, "")
			_, err := bb.bot.Request(editCaption)
			if err != nil {
				errStr := err.Error()
				if strings.Contains(errStr, "message to edit not found") || strings.Contains(errStr, "MESSAGE_ID_INVALID") {
					messagesNotFound = append(messagesNotFound, msgID)
					log.Printf("🚨 Сообщение %d поста %d не найдено (удалено)", msgID, postID)
				} else if strings.Contains(errStr, "there is no text in the message to edit") {
					// Это нормально - сообщение существует, но не имеет caption (второе и последующие фото в медиа-группе)
					// Не считаем это инцидентом
					continue
				} else if strings.Contains(errStr, "message is not modified") {
					// Сообщение существует - это нормально
					continue
				} else if strings.Contains(errStr, "message can't be edited") {
					messagesModified = true
					log.Printf("⚠️ Сообщение %d поста %d не может быть отредактировано (возможно изменено)", msgID, postID)
				} else {
					// Другая ошибка - логируем, но не считаем инцидентом (возможно временная ошибка API)
					log.Printf("⚠️ Ошибка при проверке сообщения %d поста %d: %v", msgID, postID, err)
				}
			} else {
				// Редактирование прошло успешно - это означает, что caption был изменен владельцем канала
				// и мы вернули его к оригиналу (или добавили, если его не было). Это инцидент.
				messagesModified = true
				log.Printf("🚨 Сообщение %d поста %d было изменено владельцем канала (caption изменен)", msgID, postID)
			}
		}
	}

	// Если хотя бы одно сообщение не найдено - проверяем, было ли это удаление по расписанию или инцидент
	if len(messagesNotFound) > 0 {
		now := time.Now()
		var newStatus string
		var statusReason string

		if endTime.Valid {
			if endTime.Time.After(now) {
				// end_time еще не наступил - это инцидент (удалено раньше времени)
				newStatus = "инцидент"
				statusReason = fmt.Sprintf("сообщения удалены вручную до окончания рекламы (end_time: %s, сейчас: %s)", endTime.Time.Format(time.RFC3339), now.Format(time.RFC3339))
			} else {
				// end_time уже прошел - это нормальное завершение рекламы
				newStatus = "завершил публикацию"
				statusReason = fmt.Sprintf("реклама успешно закончена (end_time: %s, сейчас: %s)", endTime.Time.Format(time.RFC3339), now.Format(time.RFC3339))
			}
		} else {
		// end_time не установлен - считаем инцидентом
		newStatus = "удален из-за инцидента"
		statusReason = "сообщения удалены вручную (end_time не установлен)"
		}

		log.Printf("🚨 Пост %d: %s (message_ids: %v)", postID, statusReason, messagesNotFound)
		result, err := bb.db.Exec(`
			UPDATE ads.posts 
			SET post_status = $1, updated_at = CURRENT_TIMESTAMP
			WHERE id = $2
		`, newStatus, postID)
		if err != nil {
			log.Printf("❌ Ошибка обновления статуса на '%s': %v", newStatus, err)
			return fmt.Errorf("failed to update status to %s: %w", newStatus, err)
		}
		rowsAffected, _ := result.RowsAffected()
		if rowsAffected > 0 {
			log.Printf("✅ Статус поста %d обновлен на '%s' (rows affected: %d)", postID, newStatus, rowsAffected)
		} else {
			log.Printf("⚠️ Статус поста %d не обновлен (rows affected: %d) - возможно пост не найден", postID, rowsAffected)
		}
		return fmt.Errorf("post messages were deleted: %s", statusReason)
	}

	// Если сообщения были изменены
	if messagesModified {
		log.Printf("🚨 Пост %d: инцидент - сообщения изменены вручную", postID)
		result, err := bb.db.Exec(`
			UPDATE ads.posts 
			SET post_status = 'удален из-за инцидента', updated_at = CURRENT_TIMESTAMP
			WHERE id = $1
		`, postID)
		if err != nil {
			log.Printf("❌ Ошибка обновления статуса на инцидент: %v", err)
			return fmt.Errorf("failed to update status to инцидент: %w", err)
		}
		rowsAffected, _ := result.RowsAffected()
		if rowsAffected > 0 {
			log.Printf("✅ Статус поста %d обновлен на 'инцидент' (rows affected: %d)", postID, rowsAffected)
		} else {
			log.Printf("⚠️ Статус поста %d не обновлен (rows affected: %d) - возможно пост не найден", postID, rowsAffected)
		}
		return fmt.Errorf("post messages were modified manually")
	}

	log.Printf("✓ Пост %d проверен, инцидентов не обнаружено", postID)
	return nil
}
