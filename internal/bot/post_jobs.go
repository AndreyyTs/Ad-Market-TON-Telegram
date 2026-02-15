package bot

import (
	"database/sql"
	"log"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// PostJobData содержит данные поста для фоновой джобы
type PostJobData struct {
	PostID    int64
	ChannelID string
	StartTime time.Time
	EndTime   time.Time
	Status    string
}

// postsPublishingJob фоновая джоба для публикации и удаления постов
func (bb *BotBackend) postsPublishingJob() {
	defer bb.wg.Done()

	ticker := time.NewTicker(30 * time.Second) // Проверяем каждые 30 секунд
	defer ticker.Stop()

	log.Println("🔄 Фоновая джоба публикации постов запущена")

	for {
		select {
		case <-bb.stopChan:
			log.Println("🛑 Остановка фоновой джобы публикации постов")
			return
		case <-ticker.C:
			bb.processScheduledPosts()
		}
	}
}

// processScheduledPosts обрабатывает запланированные посты
func (bb *BotBackend) processScheduledPosts() {
	now := time.Now()

	// Получаем посты со статусом поста "ждет публикации", которые нужно опубликовать
	// Публикуем посты со статусом контракта "контракт подтвержден владельцем канала"
	rows, err := bb.db.Query(`
		SELECT id, channel_id, start_time, end_time, contract_status, post_status
		FROM ads.posts
		WHERE post_status = 'ждет публикации'
		  AND contract_status = 'контракт подтвержден владельцем канала'
		  AND start_time IS NOT NULL
		  AND end_time IS NOT NULL
		  AND start_time <= $1
		  AND end_time > $1
		  AND published_message_id IS NULL
	`, now)
	if err != nil {
		log.Printf("❌ Ошибка получения постов для публикации: %v", err)
		return
	}
	defer rows.Close()

	var postsToPublish []PostJobData
	for rows.Next() {
		var post PostJobData
		var startTime, endTime sql.NullTime
		var contractStatus, postStatus sql.NullString
		if err := rows.Scan(&post.PostID, &post.ChannelID, &startTime, &endTime, &contractStatus, &postStatus); err != nil {
			log.Printf("⚠️ Ошибка сканирования поста: %v", err)
			continue
		}
		if startTime.Valid && endTime.Valid {
			post.StartTime = startTime.Time
			post.EndTime = endTime.Time
			if contractStatus.Valid {
				post.Status = contractStatus.String
			}
			postsToPublish = append(postsToPublish, post)
		}
	}

	// Публикуем посты, которые нужно опубликовать
	for _, post := range postsToPublish {
		// Проверяем, не был ли пост уже опубликован (может быть race condition)
		var currentContractStatus, currentPostStatus sql.NullString
		var publishedMessageID sql.NullInt64
		err := bb.db.QueryRow(`
			SELECT contract_status, post_status, published_message_id
			FROM ads.posts
			WHERE id = $1
		`, post.PostID).Scan(&currentContractStatus, &currentPostStatus, &publishedMessageID)

		if err != nil {
			log.Printf("⚠️ Ошибка проверки статуса поста %d: %v", post.PostID, err)
			continue
		}

		// Если пост уже опубликован, пропускаем
		if publishedMessageID.Valid {
			continue
		}

		// Проверяем, не был ли пост отменен (все варианты отмены)
		if currentContractStatus.String == "контракт отменен" ||
			currentContractStatus.String == "контракт отменен рекламодателем" ||
			currentContractStatus.String == "контракт просрочен" ||
			currentContractStatus.String == "контракт отменен владельцем канала" {
			continue
		}

		// Публикуем пост
		if err := bb.PublishPost(post.PostID); err != nil {
			log.Printf("❌ Ошибка публикации поста %d: %v", post.PostID, err)
			// Проверяем, не был ли бот удален из канала
			if strings.Contains(err.Error(), "chat not found") || 
			   strings.Contains(err.Error(), "not enough rights") ||
			   strings.Contains(err.Error(), "bot was kicked") {
				// Ставим статус поста "удален из-за инцидента" (бот удален из канала)
				bb.db.Exec(`
					UPDATE ads.posts 
					SET post_status = 'удален из-за инцидента', updated_at = CURRENT_TIMESTAMP
					WHERE id = $1
				`, post.PostID)
				log.Printf("🚨 Пост %d: был удален ботом - бот удален или нет прав в канале", post.PostID)
			}
			continue
		}
	}

	// Получаем опубликованные посты, которые нужно удалить (время истекло или отменены)
	rows, err = bb.db.Query(`
		SELECT id, channel_id, end_time, published_message_id
		FROM ads.posts
		WHERE post_status IN ('опубликован', 'удален из-за отмены со стороны рекламодателя', 'удален из-за отмены со стороны владельца канала')
		  AND published_message_id IS NOT NULL
		  AND (
			end_time IS NOT NULL AND end_time <= $1
			OR post_status IN ('удален из-за отмены со стороны рекламодателя', 'удален из-за отмены со стороны владельца канала')
		  )
	`, now)
	if err != nil {
		log.Printf("❌ Ошибка получения постов для удаления: %v", err)
		return
	}
	defer rows.Close()

	var postsToDelete []struct {
		PostID            int64
		ChannelID         string
		PublishedMessageID int64
	}

	for rows.Next() {
		var post struct {
			PostID            int64
			ChannelID         string
			PublishedMessageID int64
		}
		var endTime sql.NullTime
		var publishedMessageID sql.NullInt64
		if err := rows.Scan(&post.PostID, &post.ChannelID, &endTime, &publishedMessageID); err != nil {
			log.Printf("⚠️ Ошибка сканирования поста для удаления: %v", err)
			continue
		}
		if publishedMessageID.Valid {
			post.PublishedMessageID = publishedMessageID.Int64
			postsToDelete = append(postsToDelete, post)
		}
	}

	// Удаляем посты, время которых истекло или которые были отменены
	for _, post := range postsToDelete {
		// Проверяем статус поста
		var currentPostStatus sql.NullString
		err := bb.db.QueryRow(`SELECT post_status FROM ads.posts WHERE id = $1`, post.PostID).Scan(&currentPostStatus)
		if err != nil {
			log.Printf("⚠️ Ошибка получения статуса поста %d: %v", post.PostID, err)
			continue
		}

		if err := bb.DeletePost(post.PostID); err != nil {
			log.Printf("❌ Ошибка удаления поста %d: %v", post.PostID, err)
			// Если пост был изменен или удален - статус уже обновлен в DeletePost
			continue
		}

		// Если пост был удален из-за отмены, статус уже установлен
		if currentPostStatus.Valid && (currentPostStatus.String == "удален из-за отмены со стороны рекламодателя" || 
			currentPostStatus.String == "удален из-за отмены со стороны владельца канала") {
			log.Printf("✅ Пост %d удален из канала из-за отмены", post.PostID)
		}
	}

	// Проверяем опубликованные посты на инциденты (пост был изменен или удален до end_time)
	rows, err = bb.db.Query(`
		SELECT id, channel_id, end_time, published_message_id
		FROM ads.posts
		WHERE post_status = 'опубликован'
		  AND end_time IS NOT NULL
		  AND end_time > $1
		  AND published_message_id IS NOT NULL
	`, now)
	if err != nil {
		log.Printf("❌ Ошибка получения постов для проверки: %v", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var postID int64
		var channelID string
		var endTime sql.NullTime
		var publishedMessageID sql.NullInt64
		if err := rows.Scan(&postID, &channelID, &endTime, &publishedMessageID); err != nil {
			continue
		}

		if !publishedMessageID.Valid {
			continue
		}

		// Проверяем, существует ли пост в канале
		channelIDInt, err := strconv.ParseInt(channelID, 10, 64)
		if err != nil {
			continue
		}

		// Проверяем доступ к каналу через GetChatMember
		_, err = bb.bot.GetChatMember(tgbotapi.GetChatMemberConfig{
			ChatConfigWithUser: tgbotapi.ChatConfigWithUser{
				ChatID: channelIDInt,
				UserID:  bb.bot.Self.ID,
			},
		})
		if err != nil {
			// Канал недоступен или бот удален - ставим статус поста "удален из-за инцидента"
			bb.db.Exec(`
				UPDATE ads.posts 
				SET post_status = 'удален из-за инцидента', updated_at = CURRENT_TIMESTAMP
				WHERE id = $1
			`, postID)
			log.Printf("🚨 Пост %d: был удален ботом - канал недоступен или бот удален", postID)
			continue
		}

		// Проверяем, был ли пост изменен или удален владельцем канала вручную
		if err := bb.CheckPostForIncidents(postID); err != nil {
			// Инцидент обнаружен, статус уже обновлен в CheckPostForIncidents
			log.Printf("🚨 Пост %d: обнаружен инцидент - %v", postID, err)
			continue
		}
	}
}
