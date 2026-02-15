package database

import (
	"database/sql"
	"fmt"
	"log"

	"ad_market/internal/models"
)

// GetMyChannels получает каналы пользователя по адресу кошелька
func GetMyChannels(walletAddress string) ([]models.ChannelResponse, error) {
	// Сначала находим telegram_id по адресу кошелька (только незабаненные)
	var telegramID int64
	err := DB.QueryRow(`
		SELECT telegram_id 
		FROM ads.user_wallets 
		WHERE wallet_address = $1 AND ban = false
		LIMIT 1
	`, walletAddress).Scan(&telegramID)

	if err == sql.ErrNoRows {
		return []models.ChannelResponse{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get telegram_id by wallet address: %w", err)
	}

	log.Printf("📺 Поиск каналов пользователя: telegram_id=%d для кошелька %s", telegramID, walletAddress)

	// Получаем каналы пользователя
	rows, err := DB.Query(`
		SELECT 
			c.channels_id,
			c.channel_name,
			c.title,
			c.description,
			c.subscribers_count,
			c.avg_views,
			c.min_hours_duration,
			c.max_hours_duration,
			c.min_price_ton
		FROM ads.user_channels uc
		JOIN ads.channels c ON uc.channel_id = c.channels_id
		WHERE uc.telegram_id = $1 AND c.ban = FALSE
		ORDER BY c.channels_id
	`, telegramID)
	if err != nil {
		return nil, fmt.Errorf("failed to query channels: %w", err)
	}
	defer rows.Close()

	var channels []models.ChannelResponse

	for rows.Next() {
		var channel models.ChannelResponse
		var channelID, channelName, title sql.NullString
		var description sql.NullString
		var subscribersCount, avgViews, minHoursDuration, maxHoursDuration sql.NullInt32
		var minPriceTon sql.NullInt64

		err := rows.Scan(
			&channelID,
			&channelName,
			&title,
			&description,
			&subscribersCount,
			&avgViews,
			&minHoursDuration,
			&maxHoursDuration,
			&minPriceTon,
		)
		if err != nil {
			log.Printf("⚠️ Ошибка сканирования канала: %v", err)
			continue
		}

		if channelID.Valid {
			channel.ID = channelID.String
		}
		if channelName.Valid {
			channel.ChannelName = channelName.String
		}
		if title.Valid {
			channel.Title = title.String
		}
		if description.Valid {
			channel.Description = description.String
		}
		if subscribersCount.Valid {
			channel.SubscribersCount = subscribersCount.Int32
		}
		if avgViews.Valid {
			channel.AvgViews = avgViews.Int32
		}
		if minHoursDuration.Valid {
			channel.MinHoursDuration = minHoursDuration.Int32
		}
		if maxHoursDuration.Valid {
			channel.MaxHoursDuration = maxHoursDuration.Int32
		}
		if minPriceTon.Valid {
			channel.MinPriceTon = minPriceTon.Int64
		}

		channels = append(channels, channel)
	}

	log.Printf("✅ Найдено %d каналов для пользователя %d", len(channels), telegramID)

	return channels, nil
}

// GetExternalChannels получает каналы, где пользователь НЕ является владельцем
func GetExternalChannels(walletAddress string) ([]models.ChannelResponse, error) {
	// Сначала находим telegram_id по адресу кошелька (только незабаненные)
	var telegramID int64
	err := DB.QueryRow(`
		SELECT telegram_id 
		FROM ads.user_wallets 
		WHERE wallet_address = $1 AND ban = false
		LIMIT 1
	`, walletAddress).Scan(&telegramID)

	if err == sql.ErrNoRows {
		return []models.ChannelResponse{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get telegram_id by wallet address: %w", err)
	}

	log.Printf("📺 Поиск внешних каналов для пользователя: telegram_id=%d для кошелька %s", telegramID, walletAddress)

	// Получаем каналы, где пользователь НЕ является владельцем
	rows, err := DB.Query(`
		SELECT 
			c.channels_id,
			c.channel_name,
			c.title,
			c.description,
			c.subscribers_count,
			c.avg_views,
			c.min_hours_duration,
			c.max_hours_duration,
			c.min_price_ton
		FROM ads.channels c
		WHERE c.ban = FALSE
		AND c.channels_id NOT IN (
			SELECT channel_id 
			FROM ads.user_channels 
			WHERE telegram_id = $1
		)
		ORDER BY c.channels_id
	`, telegramID)
	if err != nil {
		return nil, fmt.Errorf("failed to query external channels: %w", err)
	}
	defer rows.Close()

	var channels []models.ChannelResponse

	for rows.Next() {
		var channel models.ChannelResponse
		var channelID, channelName, title sql.NullString
		var description sql.NullString
		var subscribersCount, avgViews, minHoursDuration, maxHoursDuration sql.NullInt32
		var minPriceTon sql.NullInt64

		err := rows.Scan(
			&channelID,
			&channelName,
			&title,
			&description,
			&subscribersCount,
			&avgViews,
			&minHoursDuration,
			&maxHoursDuration,
			&minPriceTon,
		)
		if err != nil {
			log.Printf("⚠️ Ошибка сканирования канала: %v", err)
			continue
		}

		if channelID.Valid {
			channel.ID = channelID.String
		}
		if channelName.Valid {
			channel.ChannelName = channelName.String
		}
		if title.Valid {
			channel.Title = title.String
		}
		if description.Valid {
			channel.Description = description.String
		}
		if subscribersCount.Valid {
			channel.SubscribersCount = subscribersCount.Int32
		}
		if avgViews.Valid {
			channel.AvgViews = avgViews.Int32
		}
		if minHoursDuration.Valid {
			channel.MinHoursDuration = minHoursDuration.Int32
		}
		if maxHoursDuration.Valid {
			channel.MaxHoursDuration = maxHoursDuration.Int32
		}
		if minPriceTon.Valid {
			channel.MinPriceTon = minPriceTon.Int64
		}

		channels = append(channels, channel)
	}

	log.Printf("✅ Найдено %d внешних каналов для пользователя %d", len(channels), telegramID)

	return channels, nil
}
