package bot

import (
	"fmt"
	"log"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (bb *BotBackend) sendMainMenu(chatID int64) error {
	text := "👋 <b>Добро пожаловать!</b>\n\n"
	text += "Выберите режим работы:\n\n"
	text += "📢 <b>Рекламодатель</b> - создание и управление черновиками постов\n"
	text += "📺 <b>Владелец канала</b> - управление вашими каналами\n"
	text += "🔗 <b>Присоединить кошелек</b> - привязка TON кошелька к аккаунту\n"

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📢 Рекламодатель", "advertiser_menu"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📺 Владелец канала", "channel_owner_menu"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔗 Присоединить кошелек", "connect_wallet"),
		),
	)

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "HTML"
	msg.ReplyMarkup = keyboard

	_, err := bb.bot.Send(msg)
	return err
}

func (bb *BotBackend) sendAdvertiserMenu(chatID int64) error {
	hasDraft, err := bb.hasDraft(chatID)
	if err != nil {
		log.Printf("⚠️ Не удалось проверить черновик: %v", err)
		hasDraft = false
	}

	text := "📢 <b>Меню рекламодателя</b>\n\n"
	text += "Управление черновиками постов:\n"
	text += "• Создайте черновик поста с текстом и фото\n"
	text += "• Просматривайте сохраненные черновики\n"

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📝 Прислать черновик поста", "send_draft"),
		),
	)

	if hasDraft {
		keyboard.InlineKeyboard = append(keyboard.InlineKeyboard,
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("👁️ Показать черновик", "show_draft"),
			),
		)
	}

	keyboard.InlineKeyboard = append(keyboard.InlineKeyboard,
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔙 Главное меню", "main_menu"),
		),
	)

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "HTML"
	msg.ReplyMarkup = keyboard

	_, err = bb.bot.Send(msg)
	return err
}

func (bb *BotBackend) sendChannelsMenu(chatID int64) error {
	channels, err := bb.getUserChannels(chatID)
	if err != nil {
		log.Printf("⚠️ Не удалось получить каналы пользователя: %v", err)
		channels = []map[string]interface{}{}
	}

	var text strings.Builder
	text.WriteString("📺 <b>Управление каналами</b>\n\n")

	if len(channels) == 0 {
		text.WriteString("У вас пока нет подключенных каналов.\n\n")
		text.WriteString("Чтобы добавить канал:\n")
		text.WriteString("1. Добавьте бота в администраторы канала\n")
		text.WriteString("2. Дайте боту права на публикацию, редактирование и удаление сообщений\n")
		text.WriteString("3. Нажмите кнопку \"Подключить канал\" и отправьте @username канала")
	} else {
		text.WriteString(fmt.Sprintf("Ваши каналы (%d):\n\n", len(channels)))
		for i, ch := range channels {
			username := ""
			if u, ok := ch["channel_name"].(string); ok && u != "" {
				username = "@" + u
			}
			title := ""
			if t, ok := ch["title"].(string); ok {
				title = t
			}
			if title == "" {
				title = "Без названия"
			}
			text.WriteString(fmt.Sprintf("%d. %s %s\n", i+1, title, username))
		}
	}

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("➕ Подключить канал", "add_channel"),
		),
	)

	if len(channels) > 0 {
		keyboard.InlineKeyboard = append(keyboard.InlineKeyboard,
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("📋 Мои каналы", "list_channels"),
			),
		)
	}

	keyboard.InlineKeyboard = append(keyboard.InlineKeyboard,
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔙 Главное меню", "main_menu"),
		),
	)

	msg := tgbotapi.NewMessage(chatID, text.String())
	msg.ParseMode = "HTML"
	msg.ReplyMarkup = keyboard

	_, err = bb.bot.Send(msg)
	return err
}

func (bb *BotBackend) handleAddChannel(chatID int64) error {
	bb.waitingForChannelMu.Lock()
	bb.waitingForChannelUsername[chatID] = true
	bb.waitingForChannelMu.Unlock()

	msg := tgbotapi.NewMessage(chatID, "📢 <b>Подключение канала</b>\n\n"+
		"Отправьте @username канала, который вы хотите подключить.\n\n"+
		"<i>Например: @mychannel</i>\n\n"+
		"⚠️ Убедитесь, что:\n"+
		"• Бот добавлен в администраторы канала\n"+
		"• У бота есть права на публикацию, редактирование и удаление сообщений")
	msg.ParseMode = "HTML"

	_, err := bb.bot.Send(msg)
	return err
}

func (bb *BotBackend) handleListChannels(chatID int64) error {
	channels, err := bb.getUserChannels(chatID)
	if err != nil {
		msg := tgbotapi.NewMessage(chatID, "❌ Ошибка при получении списка каналов: "+err.Error())
		bb.bot.Send(msg)
		return err
	}

	if len(channels) == 0 {
		msg := tgbotapi.NewMessage(chatID, "📋 У вас пока нет подключенных каналов.")
		bb.bot.Send(msg)
		return nil
	}

	var text strings.Builder
	text.WriteString("📋 <b>Ваши каналы:</b>\n\n")

	var keyboardRows [][]tgbotapi.InlineKeyboardButton
	for i, ch := range channels {
		channelName := ""
		if cn, ok := ch["channel_name"].(string); ok && cn != "" {
			channelName = "@" + cn
		}
		title := ""
		if t, ok := ch["title"].(string); ok {
			title = t
		}
		if title == "" {
			title = "Без названия"
		}

		var channelID string
		if cid, ok := ch["id"].(string); ok {
			channelID = cid
		} else {
			log.Printf("⚠️ Не удалось получить channel_id для канала %d", i)
			continue
		}

		text.WriteString(fmt.Sprintf("%d. %s %s\n", i+1, title, channelName))

		callbackData := fmt.Sprintf("delete_channel_%s", channelID)
		keyboardRows = append(keyboardRows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("❌ Удалить: %s", title), callbackData),
		))
	}

	keyboard := tgbotapi.NewInlineKeyboardMarkup(keyboardRows...)

	msg := tgbotapi.NewMessage(chatID, text.String())
	msg.ParseMode = "HTML"
	msg.ReplyMarkup = keyboard

	_, err = bb.bot.Send(msg)
	return err
}

func (bb *BotBackend) handleDeleteChannel(chatID int64, channelID string) error {
	err := bb.deleteChannel(chatID, channelID)
	if err != nil {
		msg := tgbotapi.NewMessage(chatID, "❌ Ошибка при удалении канала: "+err.Error())
		bb.bot.Send(msg)
		return err
	}

	msg := tgbotapi.NewMessage(chatID, "✅ Канал успешно удален из вашего списка.")
	bb.bot.Send(msg)

	return bb.sendChannelsMenu(chatID)
}

func (bb *BotBackend) handleRequestDraft(chatID int64) error {
	bb.waitingForDraftMu.Lock()
	bb.waitingForDraft[chatID] = true
	bb.waitingForDraftMu.Unlock()

	msg := tgbotapi.NewMessage(chatID, "📝 <b>Создание черновика поста</b>\n\n"+
		"Отправьте текст поста и/или фото.\n\n"+
		"<i>Вы можете отправить:</i>\n"+
		"• Текстовое сообщение\n"+
		"• Фото с подписью\n"+
		"• Несколько фото (медиа-группа) с подписью\n\n"+
		"Черновик будет сохранен в базе данных.")
	msg.ParseMode = "HTML"

	_, err := bb.bot.Send(msg)
	return err
}

func (bb *BotBackend) handleSendDraft(chatID int64) error {
	hasDraft, err := bb.hasDraft(chatID)
	if err != nil {
		msg := tgbotapi.NewMessage(chatID, "❌ Ошибка при проверке черновика: "+err.Error())
		bb.bot.Send(msg)
		return err
	}

	if !hasDraft {
		msg := tgbotapi.NewMessage(chatID, "📝 У вас пока нет сохраненного черновика.\n\nИспользуйте кнопку \"Прислать черновик поста\" для создания черновика.")
		bb.bot.Send(msg)
		return nil
	}

	// Отправляем черновик пользователю
	if err := bb.sendDraftToUser(chatID); err != nil {
		errorMsg := tgbotapi.NewMessage(chatID, "❌ Ошибка при отправке черновика: "+err.Error())
		bb.bot.Send(errorMsg)
		return err
	}

	successMsg := tgbotapi.NewMessage(chatID, "✅ Вот ваш сохраненный черновик поста.")
	bb.bot.Send(successMsg)

	return nil
}
