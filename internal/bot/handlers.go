package bot

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (bb *BotBackend) handleUpdate(update *tgbotapi.Update) {
	// Обработка команд
	if update.Message != nil && update.Message.IsCommand() {
		bb.handleCommand(update.Message)
		return
	}

	// Обработка callback queries (кнопки)
	if update.CallbackQuery != nil {
		bb.handleCallbackQuery(update.CallbackQuery)
		return
	}

	// Обработка данных из Telegram Mini App (WebAppData)
	// В библиотеке tgbotapi поле WebAppData не реализовано, данные приходят в Text
	// Проверяем наличие данных WebApp через Text (данные приходят как текстовое сообщение в JSON формате)
	if update.Message != nil && update.Message.Text != "" {
		// Проверяем, является ли это данными из WebApp (начинаются с JSON и содержат поле "action")
		text := strings.TrimSpace(update.Message.Text)
		if (strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) && strings.Contains(text, `"action"`) {
			// Это данные из WebApp - обрабатываем
			bb.handleWebAppData(update.Message)
			return
		}
	}

	// Обработка сообщений
	if update.Message != nil {
		bb.handleMessage(update.Message)
		return
	}
}

func (bb *BotBackend) handleCommand(msg *tgbotapi.Message) {
	chatID := msg.Chat.ID

	// Обновляем username при обработке команды
	if msg.From != nil {
		bb.updateUserUsernameFromTelegramUser(chatID, msg.From)
	}

	command := msg.Command()

	switch command {
	case "start":
		bb.sendMainMenu(chatID)
	case "channels":
		bb.sendChannelsMenu(chatID)
	case "drafts":
		bb.sendAdvertiserMenu(chatID)
	default:
		reply := tgbotapi.NewMessage(chatID, "❌ Неизвестная команда. Используйте /start")
		bb.bot.Send(reply)
	}
}

func (bb *BotBackend) handleCallbackQuery(callback *tgbotapi.CallbackQuery) {
	chatID := callback.Message.Chat.ID
	data := callback.Data

	// Обновляем username при обработке callback query
	if callback.From != nil {
		bb.updateUserUsernameFromTelegramUser(chatID, callback.From)
	}

	// Отвечаем на callback query
	callbackConfig := tgbotapi.NewCallback(callback.ID, "")
	bb.bot.Request(callbackConfig)

	switch {
	case data == "main_menu":
		bb.sendMainMenu(chatID)
	case data == "advertiser_menu":
		bb.sendAdvertiserMenu(chatID)
	case data == "channel_owner_menu":
		bb.sendChannelsMenu(chatID)
	case data == "add_channel":
		bb.handleAddChannel(chatID)
	case data == "list_channels":
		bb.handleListChannels(chatID)
	case strings.HasPrefix(data, "delete_channel_"):
		channelID := strings.TrimPrefix(data, "delete_channel_")
		if channelID != "" {
			bb.handleDeleteChannel(chatID, channelID)
		} else {
			errorMsg := tgbotapi.NewMessage(chatID, "❌ Ошибка при удалении канала.")
			bb.bot.Send(errorMsg)
		}
	case data == "send_draft":
		bb.handleRequestDraft(chatID)
	case data == "show_draft":
		bb.handleSendDraft(chatID)
	case data == "connect_wallet":
		bb.handleConnectWallet(chatID)
	default:
		log.Printf("⚠️ Неизвестный callback data: %s", data)
	}
}

func (bb *BotBackend) handleMessage(msg *tgbotapi.Message) {
	chatID := msg.Chat.ID

	// Только личные сообщения
	if msg.Chat.Type != "private" {
		return
	}

	// Обновляем username при обработке сообщения
	if msg.From != nil {
		bb.updateUserUsernameFromTelegramUser(chatID, msg.From)
	}

	userName := "Unknown"
	if msg.From != nil {
		if msg.From.UserName != "" {
			userName = "@" + msg.From.UserName
		} else {
			userName = msg.From.FirstName
			if msg.From.LastName != "" {
				userName += " " + msg.From.LastName
			}
		}
	}

	// Проверяем, ожидает ли пользователь отправки черновика
	bb.waitingForDraftMu.RLock()
	isWaitingForDraft := bb.waitingForDraft[chatID]
	bb.waitingForDraftMu.RUnlock()

	if isWaitingForDraft {
		bb.handleDraftMessage(msg, chatID, userName)
		return
	}

	// Проверяем, ожидает ли пользователь ввода username канала
	bb.waitingForChannelMu.RLock()
	isWaiting := bb.waitingForChannelUsername[chatID]
	bb.waitingForChannelMu.RUnlock()

	if isWaiting && msg.Text != "" {
		bb.handleChannelUsername(chatID, msg.Text)
		return
	}

	// Проверяем, ожидает ли пользователь ввода secret_key
	bb.waitingForSecretKeyMu.RLock()
	isWaitingForSecret := bb.waitingForSecretKey[chatID]
	bb.waitingForSecretKeyMu.RUnlock()

	if isWaitingForSecret && msg.Text != "" {
		// Извлекаем username из сообщения (без префикса @)
		username := ""
		if msg.From != nil && msg.From.UserName != "" {
			username = strings.TrimPrefix(msg.From.UserName, "@")
		}
		bb.handleSecretKeyInput(chatID, msg.Text, username)
		return
	}
}

// handleWebAppData обрабатывает данные, отправленные из Telegram Mini App через tg.sendData()
func (bb *BotBackend) handleWebAppData(msg *tgbotapi.Message) {
	chatID := msg.Chat.ID

	// Только личные сообщения
	if msg.Chat.Type != "private" {
		return
	}

	// Обновляем username при обработке WebAppData
	if msg.From != nil {
		bb.updateUserUsernameFromTelegramUser(chatID, msg.From)
	}

	// Данные из WebApp приходят в поле Text
	if msg.Text == "" {
		log.Printf("⚠️ WebAppData (Text) пусто для чата %d", chatID)
		return
	}

	data := msg.Text
	log.Printf("📱 Получены данные из Mini App от пользователя %d: %s", chatID, data)

	// Пытаемся распарсить как JSON
	var jsonData map[string]interface{}
	if err := json.Unmarshal([]byte(data), &jsonData); err == nil {
		// Данные в формате JSON
		log.Printf("📱 Распарсены JSON данные: %+v", jsonData)

		// Обрабатываем различные типы данных
		if action, ok := jsonData["action"].(string); ok {
			switch action {
			case "wallet_connected":
				// Кошелек подключен в Mini App
				walletAddress := ""
				if addr, ok := jsonData["wallet_address"].(string); ok {
					walletAddress = addr
				}
				bb.handleWalletConnectedFromMiniApp(chatID, walletAddress)
			case "post_created":
				// Пост создан в Mini App
				postID := int64(0)
				if pid, ok := jsonData["post_id"].(float64); ok {
					postID = int64(pid)
				}
				bb.handlePostCreatedFromMiniApp(chatID, postID)
			default:
				log.Printf("⚠️ Неизвестное действие из Mini App: %s", action)
				reply := tgbotapi.NewMessage(chatID, fmt.Sprintf("✅ Данные получены: %s", action))
				bb.bot.Send(reply)
			}
		} else {
			// JSON без поля action - просто отправляем подтверждение
			reply := tgbotapi.NewMessage(chatID, "✅ Данные из Mini App получены!")
			bb.bot.Send(reply)
		}
	} else {
		// Данные не в формате JSON - обрабатываем как простую строку
		log.Printf("📱 Данные не в формате JSON, обрабатываем как строку: %s", data)

		// Можно добавить обработку простых строковых команд
		reply := tgbotapi.NewMessage(chatID, fmt.Sprintf("✅ Получено из Mini App: %s", data))
		bb.bot.Send(reply)
	}
}

// handleWalletConnectedFromMiniApp обрабатывает событие подключения кошелька из Mini App
func (bb *BotBackend) handleWalletConnectedFromMiniApp(chatID int64, walletAddress string) {
	if walletAddress == "" {
		log.Printf("⚠️ Пустой адрес кошелька от пользователя %d", chatID)
		return
	}

	log.Printf("💰 Кошелек подключен в Mini App: %s (пользователь %d)", walletAddress, chatID)

	reply := tgbotapi.NewMessage(chatID, fmt.Sprintf(
		"✅ Кошелек подключен в Mini App!\n\n"+
			"Адрес: <code>%s</code>\n\n"+
			"Теперь вы можете использовать все функции приложения.",
		walletAddress))
	reply.ParseMode = "HTML"
	bb.bot.Send(reply)
}

// handlePostCreatedFromMiniApp обрабатывает событие создания поста из Mini App
func (bb *BotBackend) handlePostCreatedFromMiniApp(chatID int64, postID int64) {
	if postID == 0 {
		log.Printf("⚠️ Неверный ID поста от пользователя %d", chatID)
		return
	}

	log.Printf("📝 Пост создан в Mini App: ID=%d (пользователь %d)", postID, chatID)

	reply := tgbotapi.NewMessage(chatID, fmt.Sprintf(
		"✅ Пост успешно создан!\n\n"+
			"ID поста: %d\n\n"+
			"Вы можете отслеживать его статус в Mini App.",
		postID))
	bb.bot.Send(reply)
}

func (bb *BotBackend) handleDraftMessage(msg *tgbotapi.Message, chatID int64, userName string) {
	cleanUsername := strings.TrimPrefix(userName, "@")
	var text string
	var photoPaths []string
	var entities []tgbotapi.MessageEntity
	var captionEntities []tgbotapi.MessageEntity

	if msg.Text != "" {
		text = msg.Text
		entities = msg.Entities
	} else if msg.Caption != "" {
		text = msg.Caption
		captionEntities = msg.CaptionEntities
	}

	// Обрабатываем медиа-группу
	if msg.MediaGroupID != "" {
		bb.handleDraftMediaGroup(msg, chatID, cleanUsername)
		return
	}

	// Одиночное фото или текст
	if msg.Photo != nil && len(msg.Photo) > 0 {
		photoSize := msg.Photo[len(msg.Photo)-1]
		filePath, _, err := bb.savePhoto(photoSize.FileID, chatID, cleanUsername, int64(photoSize.FileSize))
		if err == nil {
			photoPaths = append(photoPaths, filePath)
		}
	}

	// Сохраняем черновик в БД
	if text != "" || len(photoPaths) > 0 {
		if err := bb.saveDraftPost(chatID, cleanUsername, text, photoPaths, entities, captionEntities); err != nil {
			errorMsg := tgbotapi.NewMessage(chatID, "❌ Ошибка при сохранении черновика: "+err.Error())
			bb.bot.Send(errorMsg)
		} else {
			successMsg := tgbotapi.NewMessage(chatID, fmt.Sprintf("✅ Черновик сохранен!\n\nТекст: %d символов\nФото: %d", len(text), len(photoPaths)))
			bb.bot.Send(successMsg)
			bb.sendAdvertiserMenu(chatID)
		}
	} else {
		errorMsg := tgbotapi.NewMessage(chatID, "❌ Черновик пуст. Отправьте текст и/или фото.")
		bb.bot.Send(errorMsg)
	}

	// Удаляем флаг ожидания черновика
	bb.waitingForDraftMu.Lock()
	delete(bb.waitingForDraft, chatID)
	bb.waitingForDraftMu.Unlock()
}

func (bb *BotBackend) handleDraftMediaGroup(msg *tgbotapi.Message, chatID int64, cleanUsername string) {
	mediaGroupID := msg.MediaGroupID

	// Добавляем сообщение в группу
	bb.mediaGroupsMu.Lock()
	if bb.mediaGroups[mediaGroupID] == nil {
		bb.mediaGroups[mediaGroupID] = make([]*tgbotapi.Message, 0)
	}

	// Проверяем, не добавлено ли уже это сообщение
	alreadyAdded := false
	for _, existingMsg := range bb.mediaGroups[mediaGroupID] {
		if existingMsg.MessageID == msg.MessageID {
			alreadyAdded = true
			break
		}
	}

	if !alreadyAdded {
		bb.mediaGroups[mediaGroupID] = append(bb.mediaGroups[mediaGroupID], msg)
		log.Printf("➕ Добавлено сообщение %d в группу %s (всего: %d)", msg.MessageID, mediaGroupID, len(bb.mediaGroups[mediaGroupID]))
	}

	groupSize := len(bb.mediaGroups[mediaGroupID])
	bb.mediaGroupsMu.Unlock()

	// Проверяем, не обрабатывается ли уже эта группа
	bb.processingGroupsMu.RLock()
	isProcessing := bb.processingGroups[mediaGroupID]
	bb.processingGroupsMu.RUnlock()

	if isProcessing {
		log.Printf("📎 Медиа-группа %s уже обрабатывается", mediaGroupID)
		return
	}

	// Устанавливаем флаг обработки
	bb.processingGroupsMu.Lock()
	bb.processingGroups[mediaGroupID] = true
	bb.processingGroupsMu.Unlock()

	// Ждем сбор всех фото
	go func() {
		for i := 0; i < 6; i++ {
			time.Sleep(500 * time.Millisecond)

			bb.mediaGroupsMu.RLock()
			currentSize := len(bb.mediaGroups[mediaGroupID])
			messages := bb.mediaGroups[mediaGroupID]
			bb.mediaGroupsMu.RUnlock()

			if currentSize == groupSize && i > 1 {
				// Проверяем, не сохранена ли уже эта группа
				bb.savedGroupsMu.RLock()
				alreadySaved := bb.savedGroups[mediaGroupID]
				bb.savedGroupsMu.RUnlock()

				if alreadySaved {
					log.Printf("📎 Медиа-группа %s уже сохранена, пропускаем", mediaGroupID)
					// Очищаем группу и флаги
					bb.mediaGroupsMu.Lock()
					delete(bb.mediaGroups, mediaGroupID)
					bb.mediaGroupsMu.Unlock()

					bb.processingGroupsMu.Lock()
					delete(bb.processingGroups, mediaGroupID)
					bb.processingGroupsMu.Unlock()

					bb.waitingForDraftMu.Lock()
					delete(bb.waitingForDraft, chatID)
					bb.waitingForDraftMu.Unlock()
					return
				}

				log.Printf("📎 Медиа-группа %s: собрано %d фото, сохранение...", mediaGroupID, currentSize)

				// Собираем пути к фото и entities
				photoPaths := make([]string, 0)
				seenFileIDs := make(map[string]bool)
				seenMessageIDs := make(map[int]bool)
				var captionText string
				var captionEntities []tgbotapi.MessageEntity

				for _, m := range messages {
					if seenMessageIDs[m.MessageID] {
						continue
					}
					seenMessageIDs[m.MessageID] = true

					if m.Photo != nil && len(m.Photo) > 0 {
						photoSize := m.Photo[len(m.Photo)-1]
						if seenFileIDs[photoSize.FileID] {
							continue
						}
						seenFileIDs[photoSize.FileID] = true

						filePath, _, err := bb.savePhoto(photoSize.FileID, chatID, cleanUsername, int64(photoSize.FileSize))
						if err != nil {
							log.Printf("⚠️ Не удалось сохранить фото из медиа-группы %s (message_id=%d, file_id=%s): %v", mediaGroupID, m.MessageID, photoSize.FileID, err)
							// Не пропускаем фото с ошибкой - это может привести к неполному сохранению
							// Но продолжаем обработку остальных фото
							continue
						}
						if filePath == "" {
							log.Printf("⚠️ Пустой путь к фото из медиа-группы %s (message_id=%d)", mediaGroupID, m.MessageID)
							continue
						}
						photoPaths = append(photoPaths, filePath)
					}
					if m.Caption != "" {
						captionText = m.Caption
						captionEntities = m.CaptionEntities
					}
				}

				// Сохраняем черновик в БД
				if len(photoPaths) > 0 || captionText != "" {
					log.Printf("📎 Сохранение медиа-группы %s: %d фото, текст: %d символов", mediaGroupID, len(photoPaths), len(captionText))
					if err := bb.saveDraftPost(chatID, cleanUsername, captionText, photoPaths, nil, captionEntities); err != nil {
						log.Printf("❌ Ошибка сохранения медиа-группы %s: %v", mediaGroupID, err)
						errorMsg := tgbotapi.NewMessage(chatID, "❌ Ошибка при сохранении черновика: "+err.Error())
						bb.bot.Send(errorMsg)
						// Не помечаем группу как сохраненную при ошибке
					} else {
						// Помечаем группу как сохраненную
						bb.savedGroupsMu.Lock()
						bb.savedGroups[mediaGroupID] = true
						bb.savedGroupsMu.Unlock()

						successMsg := tgbotapi.NewMessage(chatID, fmt.Sprintf("✅ Черновик сохранен!\n\nТекст: %d символов\nФото: %d", len(captionText), len(photoPaths)))
						bb.bot.Send(successMsg)
						bb.sendAdvertiserMenu(chatID)
					}
				} else {
					log.Printf("⚠️ Медиа-группа %s: нет фото и текста для сохранения", mediaGroupID)
				}

				// Очищаем группу и флаги
				bb.mediaGroupsMu.Lock()
				delete(bb.mediaGroups, mediaGroupID)
				bb.mediaGroupsMu.Unlock()

				bb.processingGroupsMu.Lock()
				delete(bb.processingGroups, mediaGroupID)
				bb.processingGroupsMu.Unlock()

				bb.waitingForDraftMu.Lock()
				delete(bb.waitingForDraft, chatID)
				bb.waitingForDraftMu.Unlock()

				// Удаляем флаг сохранения через некоторое время (очистка памяти)
				go func() {
					time.Sleep(5 * time.Minute)
					bb.savedGroupsMu.Lock()
					delete(bb.savedGroups, mediaGroupID)
					bb.savedGroupsMu.Unlock()
				}()
				return
			}
			groupSize = currentSize
		}

		// Таймаут - обрабатываем то, что есть
		bb.mediaGroupsMu.RLock()
		finalMessages := bb.mediaGroups[mediaGroupID]
		finalSize := len(finalMessages)
		bb.mediaGroupsMu.RUnlock()

		if finalSize > 0 {
			// Проверяем, не сохранена ли уже эта группа
			bb.savedGroupsMu.RLock()
			alreadySaved := bb.savedGroups[mediaGroupID]
			bb.savedGroupsMu.RUnlock()

			if alreadySaved {
				log.Printf("📎 Медиа-группа %s уже сохранена (таймаут), пропускаем", mediaGroupID)
				// Очищаем группу и флаги
				bb.mediaGroupsMu.Lock()
				delete(bb.mediaGroups, mediaGroupID)
				bb.mediaGroupsMu.Unlock()

				bb.processingGroupsMu.Lock()
				delete(bb.processingGroups, mediaGroupID)
				bb.processingGroupsMu.Unlock()

				bb.waitingForDraftMu.Lock()
				delete(bb.waitingForDraft, chatID)
				bb.waitingForDraftMu.Unlock()
				return
			}

			log.Printf("📎 Медиа-группа %s: таймаут, сохранение %d фото", mediaGroupID, finalSize)

			photoPaths := make([]string, 0)
			seenFileIDs := make(map[string]bool)
			seenMessageIDs := make(map[int]bool)
			var captionText string
			var captionEntities []tgbotapi.MessageEntity

			for _, m := range finalMessages {
				if seenMessageIDs[m.MessageID] {
					continue
				}
				seenMessageIDs[m.MessageID] = true

				if m.Photo != nil && len(m.Photo) > 0 {
					photoSize := m.Photo[len(m.Photo)-1]
					if seenFileIDs[photoSize.FileID] {
						continue
					}
					seenFileIDs[photoSize.FileID] = true

					filePath, _, err := bb.savePhoto(photoSize.FileID, chatID, cleanUsername, int64(photoSize.FileSize))
					if err != nil {
						log.Printf("⚠️ Не удалось сохранить фото из медиа-группы %s (message_id=%d, file_id=%s): %v", mediaGroupID, m.MessageID, photoSize.FileID, err)
						// Не пропускаем фото с ошибкой - это может привести к неполному сохранению
						// Но продолжаем обработку остальных фото
						continue
					}
					if filePath == "" {
						log.Printf("⚠️ Пустой путь к фото из медиа-группы %s (message_id=%d)", mediaGroupID, m.MessageID)
						continue
					}
					photoPaths = append(photoPaths, filePath)
				}
				if m.Caption != "" {
					captionText = m.Caption
					captionEntities = m.CaptionEntities
				}
			}

			if len(photoPaths) > 0 || captionText != "" {
				log.Printf("📎 Сохранение медиа-группы %s (таймаут): %d фото, текст: %d символов", mediaGroupID, len(photoPaths), len(captionText))
				if err := bb.saveDraftPost(chatID, cleanUsername, captionText, photoPaths, nil, captionEntities); err != nil {
					log.Printf("❌ Ошибка сохранения медиа-группы %s (таймаут): %v", mediaGroupID, err)
					errorMsg := tgbotapi.NewMessage(chatID, "❌ Ошибка при сохранении черновика: "+err.Error())
					bb.bot.Send(errorMsg)
					// Не помечаем группу как сохраненную при ошибке
				} else {
					// Помечаем группу как сохраненную
					bb.savedGroupsMu.Lock()
					bb.savedGroups[mediaGroupID] = true
					bb.savedGroupsMu.Unlock()

					successMsg := tgbotapi.NewMessage(chatID, fmt.Sprintf("✅ Черновик сохранен!\n\nТекст: %d символов\nФото: %d", len(captionText), len(photoPaths)))
					bb.bot.Send(successMsg)
					bb.sendAdvertiserMenu(chatID)
				}
			} else {
				log.Printf("⚠️ Медиа-группа %s (таймаут): нет фото и текста для сохранения", mediaGroupID)
			}

			bb.mediaGroupsMu.Lock()
			delete(bb.mediaGroups, mediaGroupID)
			bb.mediaGroupsMu.Unlock()

			bb.processingGroupsMu.Lock()
			delete(bb.processingGroups, mediaGroupID)
			bb.processingGroupsMu.Unlock()

			bb.waitingForDraftMu.Lock()
			delete(bb.waitingForDraft, chatID)
			bb.waitingForDraftMu.Unlock()

			// Удаляем флаг сохранения через некоторое время (очистка памяти)
			go func() {
				time.Sleep(5 * time.Minute)
				bb.savedGroupsMu.Lock()
				delete(bb.savedGroups, mediaGroupID)
				bb.savedGroupsMu.Unlock()
			}()
		}
	}()
}

func (bb *BotBackend) handleChannelUsername(chatID int64, username string) {
	bb.waitingForChannelMu.Lock()
	delete(bb.waitingForChannelUsername, chatID)
	bb.waitingForChannelMu.Unlock()

	// Обновляем username пользователя (получаем из последнего сообщения через handleMessage, но на всякий случай обновим)
	// Username уже обновлен в handleMessage, но можно добавить дополнительную проверку

	username = strings.TrimSpace(username)
	username = strings.TrimPrefix(username, "@")

	if username == "" {
		msgText := tgbotapi.NewMessage(chatID, "❌ Пожалуйста, отправьте @username канала.\n\nНапример: @mychannel")
		bb.bot.Send(msgText)
		return
	}

	// Показываем, что обрабатываем запрос
	processingMsg := tgbotapi.NewMessage(chatID, "⏳ Проверяю канал @"+username+"...")
	sentMsg, _ := bb.bot.Send(processingMsg)

	// Получаем информацию о канале
	chat, err := bb.getChannelByUsername(username)
	if err != nil {
		errorText := "❌ Ошибка при проверке канала:\n\n" + err.Error() + "\n\n"
		errorText += "Убедитесь, что:\n"
		errorText += "• Бот добавлен в администраторы канала\n"
		errorText += "• У бота есть права на публикацию, редактирование и удаление сообщений"
		errorMsg := tgbotapi.NewMessage(chatID, errorText)
		bb.bot.Send(errorMsg)
		bb.bot.Request(tgbotapi.NewDeleteMessage(chatID, sentMsg.MessageID))
		return
	}

	// Проверяем права администратора и конкретные разрешения
	if err := bb.validateChannelPermissions(chat.ID); err != nil {
		errorMsg := tgbotapi.NewMessage(chatID, "❌ Ошибка при проверке прав: "+err.Error()+"\n\n"+
			"Убедитесь, что бот имеет следующие права:\n"+
			"• Публикация сообщений\n"+
			"• Удаление сообщений\n"+
			"• Управление чатом (для просмотра постов и статистики)")
		bb.bot.Send(errorMsg)
		bb.bot.Request(tgbotapi.NewDeleteMessage(chatID, sentMsg.MessageID))
		return
	}

	// Логируем права для отладки
	perms, err := bb.checkChannelPermissions(chat.ID)
	if err == nil {
		bb.logChannelPermissions(fmt.Sprintf("%d", chat.ID), perms)
	}

	// Добавляем канал в БД
	channelID := fmt.Sprintf("%d", chat.ID)
	channelName := chat.UserName
	if channelName == "" {
		channelName = username
	}
	title := chat.Title

	if err := bb.addChannel(chatID, channelID, channelName, title); err != nil {
		errorMsg := tgbotapi.NewMessage(chatID, "❌ Ошибка при добавлении канала в БД: "+err.Error())
		bb.bot.Send(errorMsg)
		bb.bot.Request(tgbotapi.NewDeleteMessage(chatID, sentMsg.MessageID))
		return
	}

	// Удаляем сообщение "Проверяю..."
	bb.bot.Request(tgbotapi.NewDeleteMessage(chatID, sentMsg.MessageID))

	// Отправляем успешное сообщение
	successText := fmt.Sprintf("✅ Канал <b>%s</b> (@%s) успешно подключен!\n\n",
		title, channelName)
	successText += "Теперь вы можете использовать этот канал для публикации постов."
	successMsg := tgbotapi.NewMessage(chatID, successText)
	successMsg.ParseMode = "HTML"
	bb.bot.Send(successMsg)

	// Обновляем меню
	bb.sendChannelsMenu(chatID)
}

// savePhoto сохраняет фото из Telegram в папку
func (bb *BotBackend) savePhoto(fileID string, userID int64, userName string, fileSize int64) (string, int64, error) {
	file, err := bb.bot.GetFile(tgbotapi.FileConfig{FileID: fileID})
	if err != nil {
		return "", 0, fmt.Errorf("failed to get file: %w", err)
	}

	ext := filepath.Ext(file.FilePath)
	if ext == "" {
		ext = ".jpg"
	}

	timestamp := time.Now().Format("20060102_150405")
	safeUserName := strings.ReplaceAll(strings.ReplaceAll(userName, "@", ""), " ", "_")
	if safeUserName == "" {
		safeUserName = "user"
	}
	fileIDHash := fileID
	if len(fileID) > 8 {
		fileIDHash = fileID[len(fileID)-8:]
	}
	fileName := fmt.Sprintf("%s_%d_%s_%s%s", timestamp, userID, safeUserName, fileIDHash, ext)
	filePath := filepath.Join(bb.photosDir, fileName)

	// Скачиваем файл
	fileURL := file.Link(bb.bot.Token)
	resp, err := http.Get(fileURL)
	if err != nil {
		return "", 0, fmt.Errorf("failed to download file: %w", err)
	}
	defer resp.Body.Close()

	// Создаем файл на диске
	outFile, err := os.Create(filePath)
	if err != nil {
		return "", 0, fmt.Errorf("failed to create file: %w", err)
	}
	defer outFile.Close()

	// Копируем содержимое
	_, err = io.Copy(outFile, resp.Body)
	if err != nil {
		return "", 0, fmt.Errorf("failed to save file: %w", err)
	}

	// Получаем реальный размер файла
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return "", 0, fmt.Errorf("failed to get file info: %w", err)
	}

	return filePath, fileInfo.Size(), nil
}
