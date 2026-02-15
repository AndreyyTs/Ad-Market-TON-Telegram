package database

import (
	"database/sql"
	"fmt"
	"log"
	"strconv"
	"time"

	"ad_market/internal/models"
)

// CreateDealContract создает запись о смарт-контракте в БД
func CreateDealContract(contract *models.DealContract) (*models.DealContract, error) {
	query := `
		INSERT INTO ads.deal_contracts (
			post_id, contract_address, deal_id, deploy_url,
			advertiser_address, publisher_address,
			price_nano, fee_nano,
			start_time, end_time, incident_time,
			status_mask, is_deployed
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, created_at, updated_at
	`

	// Парсим время из unix timestamp (секунды) в UTC
	var startTimeUTC, endTimeUTC time.Time
	if contract.StartTime != "" {
		var startUnix int64
		if _, err := fmt.Sscanf(contract.StartTime, "%d", &startUnix); err == nil {
			startTimeUTC = time.Unix(startUnix, 0).UTC()
		} else {
			// Fallback: пытаемся распарсить как RFC3339
			if t, err := time.Parse(time.RFC3339, contract.StartTime); err == nil {
				startTimeUTC = t.UTC()
			} else {
				return nil, fmt.Errorf("invalid start_time format: %s", contract.StartTime)
			}
		}
	}
	if contract.EndTime != "" {
		var endUnix int64
		if _, err := fmt.Sscanf(contract.EndTime, "%d", &endUnix); err == nil {
			endTimeUTC = time.Unix(endUnix, 0).UTC()
		} else {
			// Fallback: пытаемся распарсить как RFC3339
			if t, err := time.Parse(time.RFC3339, contract.EndTime); err == nil {
				endTimeUTC = t.UTC()
			} else {
				return nil, fmt.Errorf("invalid end_time format: %s", contract.EndTime)
			}
		}
	}

	var createdAt, updatedAt time.Time
	err := DB.QueryRow(
		query,
		contract.PostID,
		contract.ContractAddress,
		contract.DealID,
		contract.DeployURL,
		contract.AdvertiserAddress,
		contract.PublisherAddress,
		contract.PriceNano,
		contract.FeeNano,
		startTimeUTC, // Сохраняем в БД как timestamp в UTC
		endTimeUTC,   // Сохраняем в БД как timestamp в UTC
		contract.IncidentTime,
		contract.StatusMask,
		contract.IsDeployed,
	).Scan(&contract.ID, &createdAt, &updatedAt)

	if err != nil {
		return nil, fmt.Errorf("failed to create deal contract: %w", err)
	}

	contract.CreatedAt = createdAt.Format(time.RFC3339)
	contract.UpdatedAt = updatedAt.Format(time.RFC3339)

	log.Printf("✅ Создан контракт ID=%d для поста ID=%d, адрес: %s", contract.ID, contract.PostID, contract.ContractAddress)
	return contract, nil
}

// GetDealContractByPostID получает контракт по ID поста
func GetDealContractByPostID(postID int64) (*models.DealContract, error) {
	query := `
		SELECT 
			id, post_id, contract_address, deal_id, deploy_url,
			advertiser_address, publisher_address,
			price_nano, fee_nano,
			start_time AT TIME ZONE 'UTC',
			end_time AT TIME ZONE 'UTC',
			incident_time,
			status_mask, is_deployed, deployed_at,
			created_at AT TIME ZONE 'UTC',
			updated_at AT TIME ZONE 'UTC'
		FROM ads.deal_contracts
		WHERE post_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`

	contract := &models.DealContract{}
	var startTime, endTime, createdAt, updatedAt time.Time
	var deployedAt sql.NullTime

	err := DB.QueryRow(query, postID).Scan(
		&contract.ID,
		&contract.PostID,
		&contract.ContractAddress,
		&contract.DealID,
		&contract.DeployURL,
		&contract.AdvertiserAddress,
		&contract.PublisherAddress,
		&contract.PriceNano,
		&contract.FeeNano,
		&startTime,
		&endTime,
		&contract.IncidentTime,
		&contract.StatusMask,
		&contract.IsDeployed,
		&deployedAt,
		&createdAt,
		&updatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get deal contract: %w", err)
	}

	// Конвертируем время в UTC и сохраняем как unix timestamp в секундах
	startTimeUTC := startTime.UTC()
	endTimeUTC := endTime.UTC()
	contract.StartTime = strconv.FormatInt(startTimeUTC.Unix(), 10)
	contract.EndTime = strconv.FormatInt(endTimeUTC.Unix(), 10)
	contract.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	contract.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	if deployedAt.Valid {
		contract.DeployedAt = deployedAt.Time.UTC().Format(time.RFC3339)
	}

	return contract, nil
}

// GetDealContractByAddress получает контракт по адресу контракта
func GetDealContractByAddress(contractAddress string) (*models.DealContract, error) {
	query := `
		SELECT 
			id, post_id, contract_address, deal_id, deploy_url,
			advertiser_address, publisher_address,
			price_nano, fee_nano,
			start_time AT TIME ZONE 'UTC',
			end_time AT TIME ZONE 'UTC',
			incident_time,
			status_mask, is_deployed, deployed_at,
			created_at AT TIME ZONE 'UTC',
			updated_at AT TIME ZONE 'UTC'
		FROM ads.deal_contracts
		WHERE contract_address = $1
	`

	contract := &models.DealContract{}
	var startTime, endTime, createdAt, updatedAt time.Time
	var deployedAt sql.NullTime

	err := DB.QueryRow(query, contractAddress).Scan(
		&contract.ID,
		&contract.PostID,
		&contract.ContractAddress,
		&contract.DealID,
		&contract.DeployURL,
		&contract.AdvertiserAddress,
		&contract.PublisherAddress,
		&contract.PriceNano,
		&contract.FeeNano,
		&startTime,
		&endTime,
		&contract.IncidentTime,
		&contract.StatusMask,
		&contract.IsDeployed,
		&deployedAt,
		&createdAt,
		&updatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get deal contract: %w", err)
	}

	// Конвертируем время в UTC и сохраняем как unix timestamp в секундах
	startTimeUTC := startTime.UTC()
	endTimeUTC := endTime.UTC()
	contract.StartTime = strconv.FormatInt(startTimeUTC.Unix(), 10)
	contract.EndTime = strconv.FormatInt(endTimeUTC.Unix(), 10)
	contract.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	contract.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	if deployedAt.Valid {
		contract.DeployedAt = deployedAt.Time.UTC().Format(time.RFC3339)
	}

	return contract, nil
}

// UpdateContractDeploymentStatus обновляет статус деплоя контракта
func UpdateContractDeploymentStatus(contractAddress string, isDeployed bool, statusMask uint8) error {
	query := `
		UPDATE ads.deal_contracts
		SET is_deployed = $1,
		    status_mask = $2,
		    deployed_at = CASE WHEN $1 = true THEN CURRENT_TIMESTAMP ELSE deployed_at END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE contract_address = $3
	`

	result, err := DB.Exec(query, isDeployed, statusMask, contractAddress)
	if err != nil {
		return fmt.Errorf("failed to update contract deployment status: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("contract not found: %s", contractAddress)
	}

	log.Printf("✅ Обновлен статус контракта %s: deployed=%v, statusMask=%d", contractAddress, isDeployed, statusMask)
	return nil
}

// UpdateContractStatusMask обновляет только маску статуса контракта
func UpdateContractStatusMask(contractAddress string, statusMask uint8) error {
	query := `
		UPDATE ads.deal_contracts
		SET status_mask = $1,
		    updated_at = CURRENT_TIMESTAMP
		WHERE contract_address = $2
	`

	result, err := DB.Exec(query, statusMask, contractAddress)
	if err != nil {
		return fmt.Errorf("failed to update contract status mask: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("contract not found: %s", contractAddress)
	}

	log.Printf("✅ Обновлена маска статуса контракта %s: statusMask=%d", contractAddress, statusMask)
	return nil
}

// GetPostPublisherWalletAddress получает адрес кошелька владельца канала для поста
func GetPostPublisherWalletAddress(postID int64) (string, error) {
	// Получаем первый кошелек владельца канала для данного поста
	query := `
		SELECT DISTINCT uw.wallet_address
		FROM ads.posts p
		JOIN ads.user_channels uc ON uc.channel_id = p.channel_id
		JOIN ads.user_wallets uw ON uw.telegram_id = uc.telegram_id
		WHERE p.id = $1
		  AND uw.ban = false
		LIMIT 1
	`

	var walletAddress string
	err := DB.QueryRow(query, postID).Scan(&walletAddress)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("publisher wallet address not found for post %d", postID)
	}
	if err != nil {
		return "", fmt.Errorf("failed to get publisher wallet address: %w", err)
	}

	return walletAddress, nil
}
