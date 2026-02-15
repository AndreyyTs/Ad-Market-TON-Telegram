package bot

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// checkAdminRightsJob периодически проверяет, что бот все еще админ в каналах
func (bb *BotBackend) checkAdminRightsJob() {
	defer bb.wg.Done()

	ticker := time.NewTicker(600 * time.Second) // Проверяем каждый 10 минут
	defer ticker.Stop()

	log.Println("🔄 Фоновая джоба проверки админ-прав запущена")

	// Первая проверка сразу при запуске
	bb.checkAllChannelsAdminRights()

	for {
		select {
		case <-bb.stopChan:
			log.Println("🛑 Остановка фоновой джобы проверки админ-прав")
			return
		case <-ticker.C:
			bb.checkAllChannelsAdminRights()
		}
	}
}

// checkAllChannelsAdminRights проверяет права администратора для всех каналов из БД
func (bb *BotBackend) checkAllChannelsAdminRights() {
	log.Println("🔍 Начало проверки админ-прав для всех каналов...")

	channels, err := bb.getAllChannelsFromDB()
	if err != nil {
		log.Printf("❌ Ошибка при получении каналов из БД: %v", err)
		return
	}

	if len(channels) == 0 {
		log.Println("ℹ️ Нет каналов для проверки")
		return
	}

	log.Printf("📋 Найдено %d каналов для проверки", len(channels))

	checkedCount := 0
	bannedCount := 0

	for _, ch := range channels {
		channelIDStr := ch.ChannelID
		channelID, err := strconv.ParseInt(channelIDStr, 10, 64)
		if err != nil {
			log.Printf("⚠️ Неверный формат channel_id: %s, ошибка: %v", channelIDStr, err)
			continue
		}

		// Проверяем права (включая конкретные разрешения)
		perms, err := bb.checkChannelPermissions(channelID)
		if err != nil {
			log.Printf("⚠️ Ошибка при проверке канала %s: %v", channelIDStr, err)
			// Если не удалось проверить (например, канал удален), помечаем как забаненный
			if err := bb.updateChannelBanStatus(channelIDStr, true); err != nil {
				log.Printf("❌ Ошибка при обновлении статуса бана канала %s: %v", channelIDStr, err)
			} else {
				log.Printf("🚫 Канал %s помечен как забаненный (ошибка проверки)", channelIDStr)
				bannedCount++
			}
			continue
		}

		checkedCount++

		// Логируем права для отладки
		bb.logChannelPermissions(channelIDStr, perms)

		// Проверяем, что все необходимые права присутствуют
		if !perms.HasAllRequired {
			// Не хватает прав - помечаем канал как забаненный
			if err := bb.updateChannelBanStatus(channelIDStr, true); err != nil {
				log.Printf("❌ Ошибка при обновлении статуса бана канала %s: %v", channelIDStr, err)
			} else {
				log.Printf("🚫 Канал %s помечен как забаненный (недостаточно прав)", channelIDStr)
				bannedCount++

				// Уведомляем владельца канала о недостающих правах
				bb.notifyChannelOwnerAboutPermissions(ch.TelegramID, channelIDStr, perms)
			}
		} else {
			// Все права в порядке - снимаем бан, если был установлен
			var currentBanStatus bool
			err := bb.db.QueryRow(
				`SELECT ban FROM ads.channels WHERE channels_id = $1`,
				channelIDStr,
			).Scan(&currentBanStatus)
			if err != nil {
				log.Printf("⚠️ Ошибка при проверке статуса бана канала %s: %v", channelIDStr, err)
				continue
			}

			if currentBanStatus {
				// Снимаем бан
				if err := bb.updateChannelBanStatus(channelIDStr, false); err != nil {
					log.Printf("❌ Ошибка при снятии бана канала %s: %v", channelIDStr, err)
				} else {
					log.Printf("✅ Бан с канала %s снят (все права в порядке)", channelIDStr)
					// Уведомляем владельца канала
					bb.notifyChannelOwner(ch.TelegramID, channelIDStr, true)
				}
			}
		}
	}

	log.Printf("✅ Проверка завершена: проверено %d каналов, забанено %d", checkedCount, bannedCount)
}

// notifyChannelOwner отправляет уведомление владельцу канала об изменении статуса
func (bb *BotBackend) notifyChannelOwner(telegramID int64, channelID string, isAdmin bool) {
	var channelName, title string
	err := bb.db.QueryRow(
		`SELECT channel_name, title FROM ads.channels WHERE channels_id = $1`,
		channelID,
	).Scan(&channelName, &title)
	if err != nil {
		log.Printf("⚠️ Не удалось получить информацию о канале %s: %v", channelID, err)
		channelName = channelID
		title = channelID
	}

	var messageText string
	if isAdmin {
		messageText = fmt.Sprintf("✅ Канал <b>%s</b> (@%s) снова активен!\n\n"+
			"Бот снова имеет все необходимые права:\n"+
			"• Публикация сообщений\n"+
			"• Удаление сообщений\n"+
			"• Просмотр постов и статистики", title, channelName)
	} else {
		messageText = fmt.Sprintf("⚠️ Канал <b>%s</b> (@%s) деактивирован!\n\n"+
			"Бот больше не имеет необходимых прав.\n"+
			"Добавьте бота обратно в администраторы канала с правами:\n"+
			"• Публикация сообщений\n"+
			"• Удаление сообщений\n"+
			"• Управление чатом (для просмотра постов)", title, channelName)
	}

	msg := tgbotapi.NewMessage(telegramID, messageText)
	msg.ParseMode = "HTML"

	_, err = bb.bot.Send(msg)
	if err != nil {
		log.Printf("⚠️ Не удалось отправить уведомление пользователю %d: %v", telegramID, err)
	} else {
		log.Printf("📨 Уведомление отправлено пользователю %d о канале %s", telegramID, channelID)
	}
}

// notifyChannelOwnerAboutPermissions отправляет уведомление о недостающих правах
func (bb *BotBackend) notifyChannelOwnerAboutPermissions(telegramID int64, channelID string, perms *ChannelPermissions) {
	var channelName, title string
	err := bb.db.QueryRow(
		`SELECT channel_name, title FROM ads.channels WHERE channels_id = $1`,
		channelID,
	).Scan(&channelName, &title)
	if err != nil {
		log.Printf("⚠️ Не удалось получить информацию о канале %s: %v", channelID, err)
		channelName = channelID
		title = channelID
	}

	var missingPerms []string
	if !perms.CanPostMessages {
		missingPerms = append(missingPerms, "• Публикация сообщений")
	}
	if !perms.CanDeleteMessages {
		missingPerms = append(missingPerms, "• Удаление сообщений")
	}
	if !perms.CanManageChat {
		missingPerms = append(missingPerms, "• Управление чатом (просмотр постов и статистики)")
	}

	missingPermsText := ""
	if len(missingPerms) > 0 {
		missingPermsText = strings.Join(missingPerms, "\n")
	}

	messageText := fmt.Sprintf("⚠️ Канал <b>%s</b> (@%s) деактивирован!\n\n"+
		"Бот не имеет всех необходимых прав:\n\n%s\n\n"+
		"Пожалуйста, предоставьте боту все эти права в настройках канала.",
		title, channelName, missingPermsText)

	msg := tgbotapi.NewMessage(telegramID, messageText)
	msg.ParseMode = "HTML"

	_, err = bb.bot.Send(msg)
	if err != nil {
		log.Printf("⚠️ Не удалось отправить уведомление пользователю %d: %v", telegramID, err)
	} else {
		log.Printf("📨 Уведомление о правах отправлено пользователю %d о канале %s", telegramID, channelID)
	}
}
