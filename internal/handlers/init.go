package handlers

// Глобальные переменные для зависимостей
var (
	bot interface {
		SendPostDraftToChannelOwner(postID int64, channelID string) error
		DeletePost(postID int64) error
	}
)

// InitBot инициализирует бота для handlers
func InitBot(botBackend interface {
	SendPostDraftToChannelOwner(postID int64, channelID string) error
	DeletePost(postID int64) error
}) {
	bot = botBackend
}

// GetBot возвращает глобального бота
func GetBot() interface {
	SendPostDraftToChannelOwner(postID int64, channelID string) error
	DeletePost(postID int64) error
} {
	return bot
}
