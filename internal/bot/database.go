package bot

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// updateUserUsernameFromTelegramUser обновляет username пользователя из объекта User Telegram
func (bb *BotBackend) updateUserUsernameFromTelegramUser(telegramID int64, user *tgbotapi.User) {
	if user == nil {
		return
	}
	
	username := ""
	if user.UserName != "" {
		username = strings.TrimPrefix(user.UserName, "@")
	}
	
	if username != "" {
		if err := bb.getOrCreateUser(telegramID, username); err != nil {
			log.Printf("⚠️ Не удалось обновить username для telegram_id=%d: %v", telegramID, err)
		}
	}
}

// getOrCreateUser находит или создает пользователя по telegram_id
func (bb *BotBackend) getOrCreateUser(telegramID int64, username string) error {
	var exists bool
	err := bb.db.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM ads.users WHERE telegram_id = $1)`,
		telegramID,
	).Scan(&exists)

	if err != nil {
		return fmt.Errorf("failed to check user: %w", err)
	}

	if !exists {
		_, err = bb.db.Exec(
			`INSERT INTO ads.users (telegram_id, username) VALUES ($1, $2) 
			 ON CONFLICT (telegram_id) DO UPDATE SET username = COALESCE(NULLIF($2, ''), ads.users.username)`,
			telegramID, username,
		)
		if err != nil {
			return fmt.Errorf("failed to create user: %w", err)
		}
		if username != "" {
			log.Printf("✓ Создан пользователь: telegram_id=%d, username=%s", telegramID, username)
		} else {
			log.Printf("✓ Создан пользователь: telegram_id=%d (без username)", telegramID)
		}
	} else if username != "" {
		// Обновляем username только если он не пустой и отличается от текущего
		var currentUsername sql.NullString
		err := bb.db.QueryRow(`SELECT username FROM ads.users WHERE telegram_id = $1`, telegramID).Scan(&currentUsername)
		if err == nil {
			current := ""
			if currentUsername.Valid {
				current = currentUsername.String
			}
			if current != username {
				_, err = bb.db.Exec(
					`UPDATE ads.users SET username = $1 WHERE telegram_id = $2`,
					username, telegramID,
				)
				if err != nil {
					log.Printf("⚠️ Не удалось обновить username: %v", err)
				} else {
					log.Printf("✓ Обновлен username для telegram_id=%d: '%s' -> '%s'", telegramID, current, username)
				}
			}
		}
	}

	return nil
}

// getUserChannels возвращает список каналов пользователя из БД
func (bb *BotBackend) getUserChannels(telegramID int64) ([]map[string]interface{}, error) {
	if err := bb.getOrCreateUser(telegramID, ""); err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	rows, err := bb.db.Query(`
		SELECT c.channels_id, c.channel_name, c.title, c.description, 
		       c.subscribers_count, c.avg_views, c.min_price_ton
		FROM ads.user_channels uc
		JOIN ads.channels c ON uc.channel_id = c.channels_id
		WHERE uc.telegram_id = $1 AND c.ban = FALSE
		ORDER BY c.channels_id
	`, telegramID)
	if err != nil {
		return nil, fmt.Errorf("failed to query channels: %w", err)
	}
	defer rows.Close()

	var channels []map[string]interface{}
	for rows.Next() {
		var channelID, channelName, title sql.NullString
		var description sql.NullString
		var subscribersCount, avgViews sql.NullInt32
		var minPriceTon sql.NullInt64

		if err := rows.Scan(&channelID, &channelName, &title, &description, &subscribersCount, &avgViews, &minPriceTon); err != nil {
			log.Printf("⚠️ Ошибка сканирования канала: %v", err)
			continue
		}

		channel := map[string]interface{}{}
		if channelID.Valid {
			channel["id"] = channelID.String
		}
		if channelName.Valid {
			channel["channel_name"] = channelName.String
		}
		if title.Valid {
			channel["title"] = title.String
		}
		if description.Valid {
			channel["description"] = description.String
		}
		if subscribersCount.Valid {
			channel["subscribers_count"] = subscribersCount.Int32
		}
		if avgViews.Valid {
			channel["avg_views"] = avgViews.Int32
		}
		if minPriceTon.Valid {
			channel["min_price_ton"] = minPriceTon.Int64
		}

		channels = append(channels, channel)
	}

	return channels, nil
}

// addChannel добавляет канал в БД для пользователя
func (bb *BotBackend) addChannel(telegramID int64, channelID string, channelName string, title string) error {
	if err := bb.getOrCreateUser(telegramID, ""); err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}

	// Проверяем, существует ли уже канал
	var exists bool
	err := bb.db.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM ads.channels WHERE channels_id = $1)`,
		channelID,
	).Scan(&exists)

	if err != nil {
		return fmt.Errorf("failed to check existing channel: %w", err)
	}

	if !exists {
		// Создаем новый канал
		_, err = bb.db.Exec(`
			INSERT INTO ads.channels (channels_id, channel_name, title)
			VALUES ($1, $2, $3)
			ON CONFLICT (channels_id) DO UPDATE SET channel_name = $2, title = $3
		`, channelID, channelName, title)
		if err != nil {
			return fmt.Errorf("failed to insert channel: %w", err)
		}
		log.Printf("✓ Создан канал %s (@%s)", title, channelName)
	}

	// Создаем связь в user_channels
	_, err = bb.db.Exec(`
		INSERT INTO ads.user_channels (telegram_id, channel_id)
		VALUES ($1, $2)
		ON CONFLICT (telegram_id, channel_id) DO NOTHING
	`, telegramID, channelID)
	if err != nil {
		return fmt.Errorf("failed to link channel to user: %w", err)
	}

	log.Printf("✓ Канал %s (@%s) добавлен для пользователя %d", title, channelName, telegramID)
	return nil
}

// deleteChannel удаляет связь канала с пользователем
func (bb *BotBackend) deleteChannel(telegramID int64, channelID string) error {
	result, err := bb.db.Exec(`
		DELETE FROM ads.user_channels
		WHERE telegram_id = $1 AND channel_id = $2
	`, telegramID, channelID)
	if err != nil {
		return fmt.Errorf("failed to delete channel link: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("канал не найден или не привязан к пользователю")
	}

	log.Printf("✓ Связь канала %s с пользователем %d удалена", channelID, telegramID)
	return nil
}

// saveDraftPost сохраняет или обновляет черновик поста в БД
func (bb *BotBackend) saveDraftPost(advertiserTelegramID int64, advertiserUsername string,
	text string, photoPaths []string, entities []tgbotapi.MessageEntity, captionEntities []tgbotapi.MessageEntity) error {

	if err := bb.getOrCreateUser(advertiserTelegramID, advertiserUsername); err != nil {
		return fmt.Errorf("failed to get/create user: %w", err)
	}

	// Читаем фото из файлов
	photoDataList := make([][]byte, 0, len(photoPaths))
	photoNames := make([]string, 0, len(photoPaths))

	for _, photoPath := range photoPaths {
		if photoPath == "" {
			log.Printf("⚠️ Пустой путь к фото, пропускаем")
			continue
		}
		photoData, err := os.ReadFile(photoPath)
		if err != nil {
			log.Printf("⚠️ Не удалось прочитать фото %s: %v", photoPath, err)
			// Не пропускаем фото с ошибкой - это может привести к проблемам
			// Вместо этого возвращаем ошибку, если не удалось прочитать хотя бы одно фото
			return fmt.Errorf("failed to read photo %s: %w", photoPath, err)
		}
		if len(photoData) == 0 {
			log.Printf("⚠️ Фото %s пустое, пропускаем", photoPath)
			continue
		}
		photoName := filepath.Base(photoPath)
		if photoName == "" {
			log.Printf("⚠️ Не удалось получить имя файла из пути %s", photoPath)
			continue
		}
		photoNames = append(photoNames, photoName)
		photoDataList = append(photoDataList, photoData)
	}

	// Проверяем, что количество имен и данных совпадает
	if len(photoNames) != len(photoDataList) {
		return fmt.Errorf("mismatch between photo names (%d) and photo data (%d)", len(photoNames), len(photoDataList))
	}

	// Проверяем, есть ли уже черновик у этого пользователя
	var existingDraftID int64
	err := bb.db.QueryRow(
		`SELECT id FROM ads.drafts_posts WHERE advertiser_id = $1 ORDER BY created_at DESC LIMIT 1`,
		advertiserTelegramID,
	).Scan(&existingDraftID)

	// Формируем SQL запрос для вставки/обновления составного типа
	var query string
	var args []interface{}

	if len(photoDataList) == 0 {
		// Нет фото
		if err == sql.ErrNoRows {
			query = `INSERT INTO ads.drafts_posts (advertiser_id, post_params)
			         VALUES ($1, ROW($2, ARRAY[]::ads.post_photo_type[])::ads.post_type)
			         RETURNING id`
			args = []interface{}{advertiserTelegramID, text}
		} else if err == nil {
			query = `UPDATE ads.drafts_posts
			         SET post_params = ROW($2, ARRAY[]::ads.post_photo_type[])::ads.post_type,
			             updated_at = CURRENT_TIMESTAMP
			         WHERE id = $1
			         RETURNING id`
			args = []interface{}{existingDraftID, text}
		} else {
			return fmt.Errorf("failed to check existing draft: %w", err)
		}
	} else {
		// Есть фото - формируем массив через ROW конструкторы
		photoArraySQL := "ARRAY["
		argIndex := 3

		for i := range photoDataList {
			if i > 0 {
				photoArraySQL += ", "
			}
			photoArraySQL += fmt.Sprintf("ROW($%d::VARCHAR(255), $%d::BYTEA)::ads.post_photo_type", argIndex, argIndex+1)
			argIndex += 2
		}
		photoArraySQL += "]::ads.post_photo_type[]"

		if err == sql.ErrNoRows {
			args = []interface{}{advertiserTelegramID, text}
			for i := range photoDataList {
				args = append(args, photoNames[i], photoDataList[i])
			}
			query = fmt.Sprintf(`INSERT INTO ads.drafts_posts (advertiser_id, post_params)
			                     VALUES ($1, ROW($2::TEXT, %s)::ads.post_type)
			                     RETURNING id`, photoArraySQL)
		} else if err == nil {
			args = []interface{}{existingDraftID, text}
			for i := range photoDataList {
				args = append(args, photoNames[i], photoDataList[i])
			}
			query = fmt.Sprintf(`UPDATE ads.drafts_posts
			                     SET post_params = ROW($2::TEXT, %s)::ads.post_type,
			                         updated_at = CURRENT_TIMESTAMP
			                     WHERE id = $1
			                     RETURNING id`, photoArraySQL)
		} else {
			return fmt.Errorf("failed to check existing draft: %w", err)
		}
	}

	log.Printf("💾 Сохранение черновика: %d фото, длина запроса: %d символов", len(photoDataList), len(query))
	
	// Проверяем, что количество аргументов соответствует ожидаемому
	expectedArgs := 2 // advertiserTelegramID/existingDraftID + text
	if len(photoDataList) > 0 {
		expectedArgs += len(photoDataList) * 2 // для каждого фото: name + data
	}
	if len(args) != expectedArgs {
		log.Printf("❌ Несоответствие количества аргументов: ожидалось %d, получено %d", expectedArgs, len(args))
		log.Printf("❌ SQL Query: %s", query)
		return fmt.Errorf("argument count mismatch: expected %d, got %d", expectedArgs, len(args))
	}

	var draftID int64
	err = bb.db.QueryRow(query, args...).Scan(&draftID)
	if err != nil {
		log.Printf("❌ Ошибка сохранения черновика: %v", err)
		log.Printf("❌ SQL Query: %s", query)
		log.Printf("❌ Args count: %d", len(args))
		log.Printf("❌ Photo count: %d", len(photoDataList))
		// Логируем размеры фото для отладки
		for i, photoData := range photoDataList {
			log.Printf("❌ Photo %d: name=%s, size=%d bytes", i, photoNames[i], len(photoData))
		}
		return fmt.Errorf("failed to save draft post: %w", err)
	}

	// Сохраняем entities в JSON формате
	var entitiesJSON []byte
	var captionEntitiesJSON []byte
	if len(entities) > 0 {
		entitiesJSON, err = json.Marshal(entities)
		if err != nil {
			log.Printf("⚠️ Не удалось сериализовать entities: %v", err)
		}
	}
	if len(captionEntities) > 0 {
		captionEntitiesJSON, err = json.Marshal(captionEntities)
		if err != nil {
			log.Printf("⚠️ Не удалось сериализовать caption entities: %v", err)
		}
	}

	// Обновляем entities в БД
	updateEntitiesQuery := `UPDATE ads.drafts_posts SET entities_json = $1, caption_entities_json = $2 WHERE id = $3`
	var entitiesJSONVal interface{} = nil
	var captionEntitiesJSONVal interface{} = nil
	if len(entitiesJSON) > 0 {
		entitiesJSONVal = entitiesJSON
	}
	if len(captionEntitiesJSON) > 0 {
		captionEntitiesJSONVal = captionEntitiesJSON
	}
	_, err = bb.db.Exec(updateEntitiesQuery, entitiesJSONVal, captionEntitiesJSONVal, draftID)
	if err != nil {
		log.Printf("⚠️ Не удалось сохранить entities: %v", err)
	} else {
		log.Printf("✓ Сохранены entities: text=%d, caption=%d", len(entities), len(captionEntities))
	}

	if existingDraftID != 0 {
		log.Printf("✓ Черновик обновлен: %d (рекламодатель: %d, текст: %d символов, фото: %d)",
			draftID, advertiserTelegramID, len(text), len(photoPaths))
	} else {
		log.Printf("✓ Черновик создан: %d (рекламодатель: %d, текст: %d символов, фото: %d)",
			draftID, advertiserTelegramID, len(text), len(photoPaths))
	}

	return nil
}

// hasDraft проверяет, есть ли у пользователя черновик в БД
func (bb *BotBackend) hasDraft(telegramID int64) (bool, error) {
	if err := bb.getOrCreateUser(telegramID, ""); err != nil {
		return false, fmt.Errorf("failed to get user: %w", err)
	}

	var count int
	err := bb.db.QueryRow(
		`SELECT COUNT(*) FROM ads.drafts_posts WHERE advertiser_id = $1`,
		telegramID,
	).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to check draft: %w", err)
	}

	return count > 0, nil
}

// checkChannelAdmin проверяет, является ли бот администратором канала
func (bb *BotBackend) checkChannelAdmin(chatID int64) (bool, error) {
	member, err := bb.bot.GetChatMember(tgbotapi.GetChatMemberConfig{
		ChatConfigWithUser: tgbotapi.ChatConfigWithUser{
			ChatID: chatID,
			UserID: bb.bot.Self.ID,
		},
	})
	if err != nil {
		return false, fmt.Errorf("failed to get chat member: %w", err)
	}

	isAdmin := member.Status == "administrator" || member.Status == "creator"
	return isAdmin, nil
}

// getAllChannelsFromDB получает все каналы из БД
func (bb *BotBackend) getAllChannelsFromDB() ([]struct {
	ChannelID  string
	TelegramID int64
}, error) {
	rows, err := bb.db.Query(`
		SELECT DISTINCT c.channels_id, uc.telegram_id
		FROM ads.channels c
		JOIN ads.user_channels uc ON c.channels_id = uc.channel_id
		WHERE c.ban = FALSE
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query channels: %w", err)
	}
	defer rows.Close()

	var channels []struct {
		ChannelID  string
		TelegramID int64
	}
	for rows.Next() {
		var channelID string
		var telegramID int64
		if err := rows.Scan(&channelID, &telegramID); err != nil {
			log.Printf("⚠️ Ошибка сканирования канала: %v", err)
			continue
		}
		channels = append(channels, struct {
			ChannelID  string
			TelegramID int64
		}{ChannelID: channelID, TelegramID: telegramID})
	}

	return channels, nil
}

// updateChannelBanStatus обновляет статус бана канала
func (bb *BotBackend) updateChannelBanStatus(channelID string, banned bool) error {
	_, err := bb.db.Exec(
		`UPDATE ads.channels SET ban = $1 WHERE channels_id = $2`,
		banned, channelID,
	)
	if err != nil {
		return fmt.Errorf("failed to update channel ban status: %w", err)
	}
	return nil
}

// getChannelByUsername получает информацию о канале по username через прямой HTTP запрос
func (bb *BotBackend) getChannelByUsername(username string) (*tgbotapi.Chat, error) {
	username = strings.TrimPrefix(username, "@")

	// Используем прямой HTTP запрос к Telegram API для получения канала по username
	apiURL := fmt.Sprintf("https://api.telegram.org/bot%s/getChat?chat_id=@%s", bb.bot.Token, username)

	resp, err := http.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("failed to make API request: %w", err)
	}
	defer resp.Body.Close()

	var apiResponse struct {
		OK          bool          `json:"ok"`
		Result      tgbotapi.Chat `json:"result"`
		Description string        `json:"description,omitempty"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResponse); err != nil {
		return nil, fmt.Errorf("failed to decode API response: %w", err)
	}

	if !apiResponse.OK {
		return nil, fmt.Errorf("telegram API error: %s", apiResponse.Description)
	}

	chat := apiResponse.Result

	// Проверяем, что это канал
	if chat.Type != "channel" {
		return nil, fmt.Errorf("chat is not a channel")
	}

	return &chat, nil
}
