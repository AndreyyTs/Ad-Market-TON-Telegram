package models

// DraftPostResponse представляет ответ с черновиком поста
type DraftPostResponse struct {
	ID         int64           `json:"id"`
	Text       string          `json:"text"`
	Photos     []PhotoInfo     `json:"photos"`
	Entities   []MessageEntity `json:"entities,omitempty"`
	CreatedAt  string          `json:"created_at"`
	UpdatedAt  string          `json:"updated_at"`
	TelegramID int64           `json:"telegram_id"`
	Username   string          `json:"username,omitempty"`
}

// PhotoInfo содержит информацию о фото
type PhotoInfo struct {
	Name string `json:"name"`
	Data string `json:"data"` // Base64 encoded
}

// MessageEntity представляет форматирование текста
type MessageEntity struct {
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	URL    string `json:"url,omitempty"`
	User   *User  `json:"user,omitempty"`
}

// User представляет пользователя в entity
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
}
