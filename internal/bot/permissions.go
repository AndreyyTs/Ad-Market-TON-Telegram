package bot

import (
	"fmt"
	"log"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// ChannelPermissions содержит права бота в канале
type ChannelPermissions struct {
	IsAdmin           bool
	CanPostMessages   bool
	CanDeleteMessages bool
	CanManageChat     bool // Включает просмотр статистики и постов
	HasAllRequired    bool // Все необходимые права присутствуют
}

// checkChannelPermissions проверяет конкретные права бота в канале
func (bb *BotBackend) checkChannelPermissions(chatID int64) (*ChannelPermissions, error) {
	member, err := bb.bot.GetChatMember(tgbotapi.GetChatMemberConfig{
		ChatConfigWithUser: tgbotapi.ChatConfigWithUser{
			ChatID: chatID,
			UserID: bb.bot.Self.ID,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get chat member: %w", err)
	}

	perms := &ChannelPermissions{
		IsAdmin: member.Status == "administrator" || member.Status == "creator",
	}

	if perms.IsAdmin {
		if member.Status == "creator" {
			// Создатель имеет все права
			perms.CanPostMessages = true
			perms.CanDeleteMessages = true
			perms.CanManageChat = true
		} else if member.Status == "administrator" {
			// Проверяем конкретные права администратора
			perms.CanPostMessages = member.CanPostMessages
			perms.CanDeleteMessages = member.CanDeleteMessages
			perms.CanManageChat = member.CanManageChat
		}

		// Проверяем, что все необходимые права присутствуют
		perms.HasAllRequired = perms.CanPostMessages && perms.CanDeleteMessages && perms.CanManageChat
	}

	return perms, nil
}

// validateChannelPermissions проверяет права и возвращает ошибку, если чего-то не хватает
func (bb *BotBackend) validateChannelPermissions(chatID int64) error {
	perms, err := bb.checkChannelPermissions(chatID)
	if err != nil {
		return fmt.Errorf("failed to check permissions: %w", err)
	}

	if !perms.IsAdmin {
		return fmt.Errorf("бот не является администратором канала")
	}

	var missingPerms []string
	if !perms.CanPostMessages {
		missingPerms = append(missingPerms, "публикация сообщений")
	}
	if !perms.CanDeleteMessages {
		missingPerms = append(missingPerms, "удаление сообщений")
	}
	if !perms.CanManageChat {
		missingPerms = append(missingPerms, "управление чатом (просмотр постов и статистики)")
	}

	if len(missingPerms) > 0 {
		return fmt.Errorf("отсутствуют необходимые права: %v", missingPerms)
	}

	return nil
}

// logChannelPermissions логирует права бота в канале
func (bb *BotBackend) logChannelPermissions(channelID string, perms *ChannelPermissions) {
	log.Printf("📋 Канал %s - Права бота:", channelID)
	log.Printf("   • Администратор: %v", perms.IsAdmin)
	log.Printf("   • Публикация сообщений: %v", perms.CanPostMessages)
	log.Printf("   • Удаление сообщений: %v", perms.CanDeleteMessages)
	log.Printf("   • Управление чатом (просмотр постов): %v", perms.CanManageChat)
	log.Printf("   • Все необходимые права: %v", perms.HasAllRequired)
}
