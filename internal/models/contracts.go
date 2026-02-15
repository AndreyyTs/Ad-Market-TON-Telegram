package models

// DealContract представляет информацию о смарт-контракте Deal
type DealContract struct {
	ID              int64  `json:"id"`
	PostID          int64  `json:"post_id"`
	ContractAddress string `json:"contract_address"`
	DealID          int64  `json:"deal_id"`
	DeployURL       string `json:"deploy_url"`
	AdvertiserAddress string `json:"advertiser_address"`
	PublisherAddress  string `json:"publisher_address"`
	PriceNano       int64  `json:"price_nano"`
	FeeNano         int64  `json:"fee_nano"`
	StartTime       string `json:"start_time"`
	EndTime         string `json:"end_time"`
	IncidentTime    int32  `json:"incident_time"`
	StatusMask      uint8  `json:"status_mask"`
	IsDeployed      bool   `json:"is_deployed"`
	DeployedAt      string `json:"deployed_at,omitempty"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

// GenerateDeployURLRequest представляет запрос на генерацию URL для деплоя контракта
type GenerateDeployURLRequest struct {
	PostID int64 `json:"post_id"`
}

// GenerateDeployURLResponse представляет ответ с URL для деплоя контракта
type GenerateDeployURLResponse struct {
	Success         bool   `json:"success"`
	DeployURL       string `json:"deploy_url"`
	ContractAddress string `json:"contract_address"`
	InitValue       uint64 `json:"init_value"` // сумма в nanotons для деплоя (price + fee)
	Contract        *DealContract `json:"contract,omitempty"`
	Message         string `json:"message"`
}

// CheckContractStatusResponse представляет ответ с информацией о статусе контракта
type CheckContractStatusResponse struct {
	Success                bool   `json:"success"`
	ContractAddress        string `json:"contract_address"`
	IsDeployed             bool   `json:"is_deployed"`
	StatusMask             uint8  `json:"status_mask"`
	IsPaid                 bool   `json:"is_paid"`                  // бит 0 - оплачен
	IsConfirmed            bool   `json:"is_confirmed"`             // бит 1 - подтвержден
	IsCancelled            bool   `json:"is_cancelled"`             // биты 2-3 - отменен
	CancelBits             uint8  `json:"cancel_bits"`               // биты отмены (0b00 - не отменен, 0b01 - рекламодателем, 0b10 - просрочка, 0b11 - издателем)
	IsSuccess              bool   `json:"is_success"`                // бит 4 - успешно завершено
	IsIncident             bool   `json:"is_incident"`              // бит 5 - инцидент
	IsIncidentCompleted    bool   `json:"is_incident_completed"`    // бит 6 - завершено по инциденту
	PostID                 int64  `json:"post_id,omitempty"`        // ID поста для обновления на фронтенде
	Message                string `json:"message"`
}

// ConfirmContractRequest представляет запрос на подтверждение контракта после деплоя
type ConfirmContractRequest struct {
	ContractAddress string `json:"contract_address"`
}
