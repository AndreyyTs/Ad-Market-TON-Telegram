package ton

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

var ErrAccountStateEmpty = errors.New("account state empty")

// TonAPIClient инкапсулирует HTTP‑клиент TonAPI для работы с контрактами Deal
type TonAPIClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewTonAPIClient создаёт TonAPI-клиент с базовым URL и токеном
func NewTonAPIClient(ctx context.Context) (*TonAPIClient, error) {
	baseURL := os.Getenv("TONAPI_BASE_URL")
	if baseURL == "" {
		baseURL = "https://testnet.tonapi.io"
	}

	token := os.Getenv("TONAPI_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("TONAPI_TOKEN is not set")
	}

	return &TonAPIClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: 15 * time.Second},
	}, nil
}

// getMethodResponse структура ответа от TonAPI для get-method
type getMethodResponse struct {
	Success  bool             `json:"success"`
	ExitCode int              `json:"exit_code"`
	Stack    []tvmStackRecord `json:"stack"`
}

type tvmStackRecord struct {
	Type  string           `json:"type"`
	Num   string           `json:"num,omitempty"`
	Cell  string           `json:"cell,omitempty"`
	Slice string           `json:"slice,omitempty"`
	Tuple []tvmStackRecord `json:"tuple,omitempty"`
}

type rawAccountResponse struct {
	Address       string `json:"address"`
	Status        string `json:"status"`
	Code          string `json:"code"`
	LastTransHash string `json:"last_transaction_hash"`
}

// DealContractState отражает состояние контракта Deal
type DealContractState struct {
	DealID       uint64
	StatusMask   uint8
	Price        *big.Int
	Fee          *big.Int
	StartTime    uint32
	EndTime      uint32
	IncidentTime uint32
	Advertiser   *address.Address
	Publisher    *address.Address
	IsDeployed   bool
}

// CheckContractStatus проверяет статус контракта Deal в TON блокчейне через TonAPI
func (c *TonAPIClient) CheckContractStatus(ctx context.Context, contractAddr *address.Address, contractAddrStr string) (*DealContractState, error) {
	// Конвертируем адрес в user-friendly формат (testnet bounceable) для TonAPI
	addrStr := contractAddr.Bounce(true).Testnet(true).String()

	// 1) Проверяем, что аккаунт задеплоен
	rawAcc, err := c.getAccountState(ctx, addrStr)
	if err != nil {
		if err == ErrAccountStateEmpty {
			return &DealContractState{IsDeployed: false}, nil
		}
		return nil, err
	}

	if rawAcc == nil || rawAcc.Code == "" || strings.ToLower(rawAcc.Status) == "nonexist" {
		return &DealContractState{IsDeployed: false}, nil
	}

	// 2) Вызываем getStatusInfo для получения statusMask
	statusMask, err := c.runGetStatusInfo(ctx, contractAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to get status mask: %w", err)
	}

	// 3) Вызываем getDealData для получения полных данных контракта
	dealData, err := c.runGetDealData(ctx, contractAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to get deal data: %w", err)
	}

	return &DealContractState{
		DealID:       dealData.DealID,
		StatusMask:   statusMask,
		Price:        dealData.Price,
		Fee:          dealData.Fee,
		StartTime:    dealData.StartTime,
		EndTime:      dealData.EndTime,
		IncidentTime: dealData.IncidentTime,
		Advertiser:   dealData.Advertiser,
		Publisher:    dealData.Publisher,
		IsDeployed:   true,
	}, nil
}

// runGetStatusInfo вызывает getStatusInfo и возвращает statusMask (uint8)
func (c *TonAPIClient) runGetStatusInfo(ctx context.Context, addr *address.Address) (uint8, error) {
	// Конвертируем адрес в user-friendly формат (testnet bounceable) для TonAPI
	addrStr := addr.Bounce(true).Testnet(true).String()
	url := fmt.Sprintf("%s/v2/blockchain/accounts/%s/methods/getStatusInfo", c.baseURL, addrStr)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("tonapi getStatusInfo request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("read getStatusInfo response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("getStatusInfo status %d: %s", resp.StatusCode, string(body))
	}

	var result getMethodResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return 0, fmt.Errorf("decode getStatusInfo json: %w", err)
	}

	if !result.Success {
		return 0, fmt.Errorf("getStatusInfo failed, exit_code=%d", result.ExitCode)
	}

	if len(result.Stack) == 0 {
		return 0, fmt.Errorf("empty stack in getStatusInfo response")
	}

	// getStatusInfo возвращает только statusMask (uint8)
	statusMask, err := decodeUint8(result.Stack[0])
	if err != nil {
		return 0, fmt.Errorf("decode status mask: %w", err)
	}

	return statusMask, nil
}

// DealDataResponse структура данных контракта Deal (публичная)
type DealDataResponse struct {
	DealID          uint64 `json:"deal_id"`
	StatusMask      uint8  `json:"status_mask"`
	Price           string `json:"price"`     // в nanotons
	PriceTON        string `json:"price_ton"` // в TON
	Fee             string `json:"fee"`       // в nanotons
	FeeTON          string `json:"fee_ton"`   // в TON
	StartTime       uint32 `json:"start_time"`
	StartTimeStr    string `json:"start_time_str"`
	EndTime         uint32 `json:"end_time"`
	EndTimeStr      string `json:"end_time_str"`
	IncidentTime    uint32 `json:"incident_time"`
	IncidentTimeStr string `json:"incident_time_str"`
	Advertiser      string `json:"advertiser"`
	Publisher       string `json:"publisher"`
	IsDeployed      bool   `json:"is_deployed"`
}

// dealDataResponse структура данных контракта Deal (внутренняя)
type dealDataResponse struct {
	DealID       uint64
	StatusMask   uint8
	Price        *big.Int
	Fee          *big.Int
	StartTime    uint32
	EndTime      uint32
	IncidentTime uint32
	Advertiser   *address.Address
	Publisher    *address.Address
}

// runGetDealData вызывает getDealData и возвращает полные данные контракта
func (c *TonAPIClient) runGetDealData(ctx context.Context, addr *address.Address) (*dealDataResponse, error) {
	// Конвертируем адрес в user-friendly формат (testnet bounceable) для TonAPI
	addrStr := addr.Bounce(true).Testnet(true).String()
	url := fmt.Sprintf("%s/v2/blockchain/accounts/%s/methods/getDealData", c.baseURL, addrStr)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tonapi getDealData request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read getDealData response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("getDealData status %d: %s", resp.StatusCode, string(body))
	}

	var result getMethodResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("decode getDealData json: %w", err)
	}

	if !result.Success {
		return nil, fmt.Errorf("getDealData failed, exit_code=%d", result.ExitCode)
	}

	values := flattenTuple(result.Stack)
	if len(values) < 9 {
		return nil, fmt.Errorf("invalid stack length: expected 9, got %d", len(values))
	}

	// Структура Deal:
	// dealId: uint64
	// statusMask: uint8
	// price: coins
	// fee: coins
	// startTime: uint32
	// endTime: uint32
	// incidentTime: uint32
	// advertiser: address
	// publisher: address

	dealID, err := decodeUint64(values[0])
	if err != nil {
		return nil, fmt.Errorf("decode dealId: %w", err)
	}

	statusMask, err := decodeUint8(values[1])
	if err != nil {
		return nil, fmt.Errorf("decode statusMask: %w", err)
	}

	price, err := decodeBigInt(values[2])
	if err != nil {
		return nil, fmt.Errorf("decode price: %w", err)
	}

	fee, err := decodeBigInt(values[3])
	if err != nil {
		return nil, fmt.Errorf("decode fee: %w", err)
	}

	startTime, err := decodeUint32(values[4])
	if err != nil {
		return nil, fmt.Errorf("decode startTime: %w", err)
	}

	endTime, err := decodeUint32(values[5])
	if err != nil {
		return nil, fmt.Errorf("decode endTime: %w", err)
	}

	incidentTime, err := decodeUint32(values[6])
	if err != nil {
		return nil, fmt.Errorf("decode incidentTime: %w", err)
	}

	advertiser, err := decodeAddr(values[7])
	if err != nil {
		return nil, fmt.Errorf("decode advertiser: %w", err)
	}

	publisher, err := decodeAddr(values[8])
	if err != nil {
		return nil, fmt.Errorf("decode publisher: %w", err)
	}

	return &dealDataResponse{
		DealID:       dealID,
		StatusMask:   statusMask,
		Price:        price,
		Fee:          fee,
		StartTime:    startTime,
		EndTime:      endTime,
		IncidentTime: incidentTime,
		Advertiser:   advertiser,
		Publisher:    publisher,
	}, nil
}

// GetDealData получает полные данные контракта Deal через TonAPI
func (c *TonAPIClient) GetDealData(ctx context.Context, contractAddr *address.Address) (*DealDataResponse, error) {
	// Конвертируем адрес в user-friendly формат (testnet bounceable) для TonAPI
	addrStr := contractAddr.Bounce(true).Testnet(true).String()

	// Проверяем, что контракт задеплоен
	state, err := c.CheckContractStatus(ctx, contractAddr, addrStr)
	if err != nil {
		return nil, fmt.Errorf("failed to check contract status: %w", err)
	}

	if !state.IsDeployed {
		return &DealDataResponse{
			IsDeployed: false,
		}, nil
	}

	// Получаем данные контракта
	dealData, err := c.runGetDealData(ctx, contractAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to get deal data: %w", err)
	}

	// Конвертируем в публичную структуру
	priceNano := dealData.Price.Uint64()
	feeNano := dealData.Fee.Uint64()
	priceTON := fmt.Sprintf("%.9f", float64(priceNano)/1e9)
	feeTON := fmt.Sprintf("%.9f", float64(feeNano)/1e9)

	return &DealDataResponse{
		DealID:          dealData.DealID,
		StatusMask:      dealData.StatusMask,
		Price:           fmt.Sprintf("%d", priceNano),
		PriceTON:        priceTON,
		Fee:             fmt.Sprintf("%d", feeNano),
		FeeTON:          feeTON,
		StartTime:       dealData.StartTime,
		StartTimeStr:    time.Unix(int64(dealData.StartTime), 0).Format(time.RFC3339),
		EndTime:         dealData.EndTime,
		EndTimeStr:      time.Unix(int64(dealData.EndTime), 0).Format(time.RFC3339),
		IncidentTime:    dealData.IncidentTime,
		IncidentTimeStr: fmt.Sprintf("%d seconds (%s)", dealData.IncidentTime, time.Duration(dealData.IncidentTime)*time.Second),
		Advertiser:      dealData.Advertiser.String(),
		Publisher:       dealData.Publisher.String(),
		IsDeployed:      true,
	}, nil
}

// getAccountState проверяет что аккаунт задеплоен
func (c *TonAPIClient) getAccountState(ctx context.Context, addr string) (*rawAccountResponse, error) {
	url := fmt.Sprintf("%s/v2/blockchain/accounts/%s", c.baseURL, addr)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build account request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tonapi account request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read account response: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrAccountStateEmpty
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("account status %d: %s", resp.StatusCode, string(body))
	}

	var acc rawAccountResponse
	if err := json.Unmarshal(body, &acc); err != nil {
		return nil, fmt.Errorf("decode account json: %w", err)
	}

	if strings.ToLower(acc.Status) == "nonexist" || acc.Code == "" {
		return nil, ErrAccountStateEmpty
	}

	return &acc, nil
}

// decodeAddr превращает stack record в address.Address
func decodeAddr(v tvmStackRecord) (*address.Address, error) {
	switch v.Type {
	case "null", "nan":
		return address.NewAddressNone(), nil
	case "cell":
		cellObj, err := parseCellString(v.Cell)
		if err != nil {
			return nil, fmt.Errorf("parse cell: %w", err)
		}
		return cellObj.BeginParse().MustLoadAddr(), nil
	case "slice":
		cellObj, err := parseCellString(v.Slice)
		if err != nil {
			return nil, fmt.Errorf("parse slice: %w", err)
		}
		return cellObj.BeginParse().MustLoadAddr(), nil
	default:
		return nil, fmt.Errorf("unexpected stack item type: %s", v.Type)
	}
}

// decodeBigInt достает big.Int из stack record (type=num)
func decodeBigInt(v tvmStackRecord) (*big.Int, error) {
	if v.Type != "num" {
		return nil, fmt.Errorf("expected num, got %s", v.Type)
	}
	numStr := v.Num
	base := 10
	if strings.HasPrefix(strings.ToLower(numStr), "0x") {
		numStr = numStr[2:]
		base = 16
	}

	bi, ok := new(big.Int).SetString(numStr, base)
	if !ok {
		return nil, fmt.Errorf("cannot parse num %q", v.Num)
	}
	return bi, nil
}

// decodeUint8 достает uint8 из stack record
func decodeUint8(v tvmStackRecord) (uint8, error) {
	bi, err := decodeBigInt(v)
	if err != nil {
		return 0, err
	}
	if !bi.IsUint64() || bi.Uint64() > 255 {
		return 0, fmt.Errorf("value out of uint8 range: %s", bi.String())
	}
	return uint8(bi.Uint64()), nil
}

// decodeUint32 достает uint32 из stack record
func decodeUint32(v tvmStackRecord) (uint32, error) {
	bi, err := decodeBigInt(v)
	if err != nil {
		return 0, err
	}
	if !bi.IsUint64() || bi.Uint64() > 0xFFFFFFFF {
		return 0, fmt.Errorf("value out of uint32 range: %s", bi.String())
	}
	return uint32(bi.Uint64()), nil
}

// decodeUint64 достает uint64 из stack record
func decodeUint64(v tvmStackRecord) (uint64, error) {
	bi, err := decodeBigInt(v)
	if err != nil {
		return 0, err
	}
	if !bi.IsUint64() {
		return 0, fmt.Errorf("value out of uint64 range: %s", bi.String())
	}
	return bi.Uint64(), nil
}

// flattenTuple: если метод вернул один элемент типа tuple, раскрываем его
func flattenTuple(stack []tvmStackRecord) []tvmStackRecord {
	if len(stack) == 1 && stack[0].Type == "tuple" {
		return stack[0].Tuple
	}
	return stack
}

// parseCellString принимает строку BOC (base64 или hex) и возвращает *cell.Cell
func parseCellString(s string) (*cell.Cell, error) {
	if s == "" {
		return nil, fmt.Errorf("empty cell string")
	}

	// Сначала пробуем base64
	if data, err := base64.StdEncoding.DecodeString(s); err == nil {
		if c, err := cell.FromBOC(data); err == nil {
			return c, nil
		}
	}

	// Потом hex
	if data, err := hex.DecodeString(s); err == nil {
		if c, err := cell.FromBOC(data); err == nil {
			return c, nil
		}
	}

	return nil, fmt.Errorf("cannot decode cell string")
}
