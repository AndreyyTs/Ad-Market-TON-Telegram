package models

// CreatePostRequest представляет запрос на создание поста из черновика
type CreatePostRequest struct {
	DraftID   int64  `json:"draft_id"`   // ID черновика
	ChannelID string `json:"channel_id"` // ID канала
	StartTime string `json:"start_time"` // Время начала публикации (ISO 8601)
	EndTime   string `json:"end_time"`   // Время окончания публикации (ISO 8601)
	PriceTon  int64  `json:"price_ton"`  // Цена в TON
}

// PostResponse представляет информацию о посте
type PostResponse struct {
	ID            int64  `json:"id"`
	AdvertiserID  int64  `json:"advertiser_id"`
	AdvertiserUsername string `json:"advertiser_username,omitempty"`
	ChannelID     string `json:"channel_id"`
	ContractStatus     string `json:"contract_status"`      // статус контракта
	PostStatus  string `json:"post_status"`  // статус поста
	Status             string `json:"status,omitempty"`   // устаревшее поле для обратной совместимости
	StartTime     string `json:"start_time,omitempty"`
	EndTime       string `json:"end_time,omitempty"`
	PriceTon      int64  `json:"price_ton"`
	Description   string `json:"description,omitempty"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	// Роль пользователя относительно поста
	IsAdvertiser  bool `json:"is_advertiser"`  // Пользователь - рекламодатель
	IsChannelOwner bool `json:"is_channel_owner"` // Пользователь - владелец канала
	// Информация о смарт-контракте
	ContractAddress string `json:"contract_address,omitempty"` // Адрес смарт-контракта Deal, если существует
}

// PostFilters представляет фильтры для поиска постов
type PostFilters struct {
	Role     string `json:"role"`     // "advertiser", "channel_owner", "all" (по умолчанию)
	Status   string `json:"status"`   // статус поста или "all" (по умолчанию)
	DateFrom string `json:"date_from"` // дата начала периода (ISO 8601)
	DateTo   string `json:"date_to"`   // дата окончания периода (ISO 8601)
	SortBy   string `json:"sort_by"`   // "created_at", "start_time", "end_time", "status" (по умолчанию "created_at")
	SortOrder string `json:"sort_order"` // "asc", "desc" (по умолчанию "desc")
	AdvertiserUsername string `json:"advertiser_username"` // username создателя или "all"
	ChannelID string `json:"channel_id"` // ID канала или "all"
}
