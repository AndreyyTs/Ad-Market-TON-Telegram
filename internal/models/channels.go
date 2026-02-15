package models

// ChannelResponse представляет информацию о канале
type ChannelResponse struct {
	ID                string `json:"id"`
	ChannelName       string `json:"channel_name"`
	Title             string `json:"title"`
	Description       string `json:"description,omitempty"`
	SubscribersCount  int32  `json:"subscribers_count"`
	AvgViews          int32  `json:"avg_views"`
	MinHoursDuration  int32  `json:"min_hours_duration"`
	MaxHoursDuration  int32  `json:"max_hours_duration"`
	MinPriceTon       int64  `json:"min_price_ton"`
}
