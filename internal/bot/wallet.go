package bot

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// handleConnectWallet обрабатывает запрос на подключение кошелька
func (bb *BotBackend) handleConnectWallet(chatID int64) error {
	bb.waitingForSecretKeyMu.Lock()
	bb.waitingForSecretKey[chatID] = true
	bb.waitingForSecretKeyMu.Unlock()

	text := "🔗 <b>Присоединение кошелька</b>\n\n"
	text += "Чтобы привязать ваш TON кошелек к аккаунту Telegram:\n\n"
	text += "1. Подключите кошелек на сайте через TON Connect\n"
	text += "2. Скопируйте <b>Secret Key</b> с сайта\n"
	text += "3. Отправьте его сюда\n\n"
	text += "⚠️ <i>Secret Key виден только вам на сайте после подключения кошелька</i>"

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "HTML"

	_, err := bb.bot.Send(msg)
	return err
}

// handleSecretKeyInput обрабатывает ввод secret_key и привязывает кошелек
func (bb *BotBackend) handleSecretKeyInput(chatID int64, secretKey string, telegramUsername string) error {
	bb.waitingForSecretKeyMu.Lock()
	delete(bb.waitingForSecretKey, chatID)
	bb.waitingForSecretKeyMu.Unlock()

	secretKey = strings.TrimSpace(secretKey)

	if secretKey == "" {
		msg := tgbotapi.NewMessage(chatID, "❌ Secret Key не может быть пустым. Попробуйте еще раз.")
		bb.bot.Send(msg)
		return bb.handleConnectWallet(chatID)
	}

	// Используем username из Telegram, если он передан и не пустой
	username := strings.TrimSpace(telegramUsername)

	// Если username не передан или пустой, пытаемся получить из БД
	if username == "" {
		var dbUsername sql.NullString
		dbErr := bb.db.QueryRow(`SELECT username FROM ads.users WHERE telegram_id = $1`, chatID).Scan(&dbUsername)
		if dbErr == nil && dbUsername.Valid && dbUsername.String != "" {
			username = dbUsername.String
			log.Printf("📝 Использован username из БД для telegram_id=%d: %s", chatID, username)
		} else {
			log.Printf("⚠️ Username не найден для telegram_id=%d (telegramUsername: '%s')", chatID, telegramUsername)
		}
	} else {
		log.Printf("📝 Получен username из Telegram для telegram_id=%d: %s", chatID, username)
	}

	// Ищем кошелек по secret_key
	var walletAddress string
	var err error
	query := `SELECT wallet_address FROM ads.wallets WHERE secret_key = $1`
	err = bb.db.QueryRow(query, secretKey).Scan(&walletAddress)
	if err == sql.ErrNoRows {
		msg := tgbotapi.NewMessage(chatID, "❌ Кошелек с таким Secret Key не найден.\n\n"+
			"Убедитесь, что:\n"+
			"• Вы подключили кошелек на сайте\n"+
			"• Скопировали Secret Key правильно\n"+
			"• Secret Key актуален (не был заменен)")
		bb.bot.Send(msg)
		return fmt.Errorf("wallet not found for secret_key")
	}
	if err != nil {
		log.Printf("❌ Ошибка поиска кошелька: %v", err)
		msg := tgbotapi.NewMessage(chatID, "❌ Ошибка при поиске кошелька. Попробуйте позже.")
		bb.bot.Send(msg)
		return fmt.Errorf("database error: %w", err)
	}

	// Начинаем транзакцию
	tx, err := bb.db.Begin()
	if err != nil {
		log.Printf("❌ Ошибка начала транзакции: %v", err)
		msg := tgbotapi.NewMessage(chatID, "❌ Ошибка при подключении кошелька. Попробуйте позже.")
		bb.bot.Send(msg)
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Убеждаемся, что пользователь существует
	if err := bb.getOrCreateUser(chatID, username); err != nil {
		tx.Rollback()
		log.Printf("❌ Ошибка создания пользователя: %v", err)
		msg := tgbotapi.NewMessage(chatID, "❌ Ошибка при создании пользователя.")
		bb.bot.Send(msg)
		return fmt.Errorf("failed to create user: %w", err)
	}

	// Добавляем/обновляем связь в user_wallets (снимаем бан если был)
	upsertQuery := `
		INSERT INTO ads.user_wallets (telegram_id, wallet_address, ban)
		VALUES ($1, $2, false)
		ON CONFLICT (telegram_id, wallet_address) 
		DO UPDATE SET ban = false
	`
	_, err = tx.Exec(upsertQuery, chatID, walletAddress)
	if err != nil {
		tx.Rollback()
		log.Printf("❌ Ошибка привязки кошелька: %v", err)
		msg := tgbotapi.NewMessage(chatID, "❌ Ошибка при привязке кошелька. Попробуйте позже.")
		bb.bot.Send(msg)
		return fmt.Errorf("failed to link wallet: %w", err)
	}

	// Генерируем новый secret_key для безопасности
	newSecretKey := bb.generateNewSecretKey()
	updateSecretQuery := `UPDATE ads.wallets SET secret_key = $1 WHERE wallet_address = $2`
	_, err = tx.Exec(updateSecretQuery, newSecretKey, walletAddress)
	if err != nil {
		tx.Rollback()
		log.Printf("⚠️ Ошибка обновления secret_key: %v", err)
		// Не критично, продолжаем
	}

	// Коммитим транзакцию
	if err = tx.Commit(); err != nil {
		log.Printf("❌ Ошибка коммита транзакции: %v", err)
		msg := tgbotapi.NewMessage(chatID, "❌ Ошибка при подключении кошелька. Попробуйте позже.")
		bb.bot.Send(msg)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	log.Printf("✅ Кошелек %s привязан к telegram_id=%d", walletAddress, chatID)

	// Отправляем успешное сообщение
	successText := fmt.Sprintf("✅ <b>Кошелек успешно подключен!</b>\n\n"+
		"Адрес кошелька:\n<code>%s</code>\n\n"+
		"Теперь вы можете использовать функции рекламодателя и владельца канала.",
		walletAddress)
	msg := tgbotapi.NewMessage(chatID, successText)
	msg.ParseMode = "HTML"
	bb.bot.Send(msg)

	// Возвращаемся в главное меню
	return bb.sendMainMenu(chatID)
}

// generateNewSecretKey генерирует новый secret_key (используем тот же формат что в handlers)
func (bb *BotBackend) generateNewSecretKey() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b[:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" + hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:])
}
