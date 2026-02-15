package ton

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

// DEAL_CONTRACT_CODE_HEX - скомпилированный код контракта Deal в формате hex
const DEAL_CONTRACT_CODE_HEX = "b5ee9c7241021c01000684000114ff00f4a413f4bcf2c80b010201620217048ad0eda2edfbf891f240ed44d0f82301d33fd307fa00fa00d31fd31fd31ffa48fa48300ad72c23f43b277ce302d72c2343b277ace302d72c21bb277a84e302d72c20bb277a840305070d01fe308200fff1f89222c705f2f48200fff727c000f2f45383be8e3c380578b106c8cb3f16cb075003fa0201fa02cb1f12cb1fcb1ffa52fa52c9ed5482080f42408010fb02f8928306c8cf850812fa5270cf0b6ec901fb00e08200fff3f8975376a0bef2f48200fff45194bb19f2f48200fff725c200f2f48200fff724c200f2f40400508200fff75323bcf2f40571b106c8cb3f16cb075003fa0201fa02cb1f12cb1fcb1ffa52fa52c9ed5401fc308200fff1f8922bc705f2f48200fff227c001f2f45183be8e530578b106c8cb3f16cb0723fa0222fa02cb1f14cb1f12cb1f5230fa5214fa52c9ed5482080f42408010fb0212a071c8cf850813fa5201fa0270cf0b6ac901fb00f8928306c8cf850812fa5270cf0b6ec901fb00e00572b106c8cb3f16cb0723fa0222fa02060052cb1f14cb1f12cb1f13fa5213fa52c9ed54a08010fb02f8928306c8cf850812fa5270cf0b6ec901fb00026a308200fff1f89222c705917f97f8922bc705c300e2f2f48200fff22773b0c300f2f426c001e30226c003925f0ae30d8200fff8f2f0080900d038f89228c705940574b105def89229c7059505800cb105de06c8cb3f15cb0723fa0222fa02cb1f13cb1f13cb1f5230fa5214fa52c9ed5482080f42408010fb0258a071c8cf850813fa5201fa0270cf0b6ac901fb00f8928306c8cf850812fa5270cf0b6ec901fb0002fc5383bb8e6a38f89228c705940574b105def89229c7059505800cb105de06c8cb3f15cb0723fa0222fa02cb1f13cb1f13cb1f5230fa5214fa52c9ed5482080f42408010fb0258a071c8cf850813fa5201fa0270cf0b6ac901fb00f8928306c8cf850812fa5270cf0b6ec901fb00db31e05338bb955382bbc3009170e2e3020a0c02fef89221c705940674b106def8922ac7059506800cb106de27c8cb3f27cf0b0726fa0225fa0224cf0b1f23cf0b1f22cf0b1f5210fa5252a0fa52c9ed545183a125a85323a1a9045350a171c8cf850852b0fa525003fa0270cf0b6ac958fb0071c8cf850852b0fa5258fa0270cf0b6ac901fb008971c8cf850812fa5225fa0270150b0080cf0b6ac901fb0006c8cb3f15cb075003fa0201fa02cb1fcb1fcb1ffa52fa52c9ed5482080f42408010fb02f8928306c8cf850812fa5270cf0b6ec901fb00db3100045f0a0332e302d72c213b277a84e302d72c20b277a81431e302840ff2f00e121403fe308200fff1f8928d08600169b38f70d0ae383de38a2f8fe801259e4904734b51f0ed598c68cfe0652d9794c705917f97f89222c705c300e2917f97f8922bc705c300e2f2f48200fff227c003f2f4f8928d08600169b38f70d0ae383de38a2f8fe801259e4904734b51f0ed598c68cfe0652d9794c705e3025321a019bbe3020f1011007638058020b106c8cb3f16cb0723fa0222fa02cb1f14cb1f12cb1f13fa5213fa52c9ed54a08010fb02f8928306c8cf850812fa5270cf0b6ec901fb000074058020b106c8cb3f16cb0723fa0222fa02cb1f14cb1f12cb1f13fa5213fa52c9ed54a08010fb02f8928306c8cf850812fa5270cf0b6ec901fb00000c8200fff8f2f001fe398200fff1f8928d08600169b38f70d0ae383de38a2f8fe801259e4904734b51f0ed598c68cfe0652d9794c705f2f48200fff227c023f2f408fa00fa00308200fff35312a028bbf2f471c8cf850852c0fa5258fa0270cf0b6ac901fb0071c8cf850852a0fa5258fa0270cf0b6ac901fb0082080f42408010fb02058040b1061300a0c8cb3f16cb075003fa0201fa02cb1f12cb1fcb1ffa52fa52c9ed548d08600169b38f70d0ae383de38a2f8fe801259e4904734b51f0ed598c68cfe0652d97948306c8cf850812fa5270cf0b6ec901fb0002fe8200fff1f8922bc705f2f48200fff227c003f2f48200fff85da0500abb19f2f4058010b106c8cb3f16cb0723fa0222fa02cb1f14cb1f12cb1f13fa525230fa52c9ed5482080f42408010fb0271c8cf850814fa5258fa0270cf0b6ac958fb008971c8cf850812fa5258fa0270cf0b6ac901fb00f8928306c8cf850812fa5270151600438005a6ce3dc342b8e0f78e28be3fa00496792411cd2d47c3b56631a33f8194b65e50000ecf0b6ec901fb0002012018190031bf91176a268699fe983fd007d00698fe98fe98ffd247d241840201201a1b0009b9b30f82a80017b9112ed44d0d33f31d70b078ad230526"

// ContractDealData представляет структуру данных контракта Deal
type ContractDealData struct {
	DealID       uint64          // ID сделки - уникальный идентификатор сделки
	StatusMask   uint8           // маска состояния сделки
	Price        tlb.Coins       // цена сделки (в nanotons)
	Fee          tlb.Coins       // комиссия за сделку (в nanotons)
	StartTime    uint32          // timestamp - время начала сделки секунды Unix
	EndTime      uint32          // timestamp - время окончания сделки секунды Unix
	IncidentTime uint32          // время удержания средств до перевода на адрес издателя секунды
	Advertiser   address.Address // адрес рекламодателя
	Publisher    address.Address // адрес издателя
}

// DeployResult содержит результат генерации ссылки для деплоя
type DeployResult struct {
	DeployURL    string `json:"deploy_url"`
	ContractAddr string `json:"contract_address"`
	InitValue    uint64 `json:"init_value"`
}

// GenerateSendInitURL создает ссылку для sendInit (инициализация контракта Deal)
// Возвращает данные для ton://transfer с init и payload (opcode InitDeal)
func GenerateSendInitURL(config ContractDealData) (*DeployResult, error) {
	// Вычисляем initValue (price + fee согласно контракту)
	initValueCoins := config.Price.MustAdd(config.Fee)
	initValue := initValueCoins.Nano().Uint64()

	// Загружаем скомпилированный код контракта
	codeCell, err := loadContractCodeFromHex()
	if err != nil {
		return nil, fmt.Errorf("ошибка загрузки кода контракта: %w", err)
	}

	// Создаем init data cell
	dataCell, err := createInitData(config)
	if err != nil {
		return nil, fmt.Errorf("ошибка создания init data: %w", err)
	}

	// Создаем StateInit вручную, как в TypeScript (@ton/core)
	stateInitCell := cell.BeginCell().
		MustStoreBoolBit(false). // split_depth: none (0)
		MustStoreBoolBit(false). // special: none (0)
		MustStoreBoolBit(true).  // code: present (1)
		MustStoreRef(codeCell).  // code reference
		MustStoreBoolBit(true).  // data: present (1)
		MustStoreRef(dataCell).  // data reference
		MustStoreBoolBit(false). // library: none (0)
		EndCell()

	// Определяем сеть на основе адреса рекламодателя или издателя
	// Делаем это ДО вычисления адреса контракта, чтобы использовать правильный workchain
	advertiserAddrStr := config.Advertiser.String()
	publisherAddrStr := config.Publisher.String()
	isTestnet := IsTestnet(advertiserAddrStr) || IsTestnet(publisherAddrStr)

	// Также проверяем workchain адресов для более точного определения сети
	advertiserWorkchain := config.Advertiser.Workchain()
	publisherWorkchain := config.Publisher.Workchain()
	if advertiserWorkchain == -1 || publisherWorkchain == -1 {
		isTestnet = true
	}

	// Вычисляем адрес контракта из StateInit
	// ВСЕГДА используем workchain 0 для вычисления адреса
	// Но применяем testnet флаги при форматировании, если это testnet
	stateInit := &tlb.StateInit{
		Code: codeCell,
		Data: dataCell,
	}
	// Всегда используем workchain 0
	contractAddr := stateInit.CalcAddress(0)

	// Создаем body для InitDeal (opcode 0x7e8764ef)
	bodyCell := cell.BeginCell().
		MustStoreUInt(0x7e8764ef, 32).
		EndCell()

	// Сериализуем в BOC
	initBOC := stateInitCell.ToBOC()
	bodyBOC := bodyCell.ToBOC()

	// Используем RawURLEncoding для URL-safe base64 без padding
	initBase64URL := base64.RawURLEncoding.EncodeToString(initBOC)
	bodyBase64URL := base64.RawURLEncoding.EncodeToString(bodyBOC)

	// Преобразуем адрес контракта в user-friendly формат используя только tonutils-go
	// Используем методы .Bounce() и .Testnet() для форматирования адреса
	// Адрес будет иметь workchain 0, но с testnet флагами (начинается с 'k'), если это testnet
	addrStr := contractAddr.Bounce(true).Testnet(isTestnet).String()

	// Генерируем ссылку ton:// согласно документации TON
	deployURL := fmt.Sprintf("ton://transfer/%s?amount=%d&init=%s&bin=%s",
		addrStr, initValue, initBase64URL, bodyBase64URL)

	return &DeployResult{
		DeployURL:    deployURL,
		ContractAddr: addrStr,
		InitValue:    initValue,
	}, nil
}

// loadContractCodeFromHex загружает скомпилированный код контракта из константы hex
func loadContractCodeFromHex() (*cell.Cell, error) {
	// Проверяем переменную окружения для загрузки из файла (для отладки)
	if bocFile := os.Getenv("CONTRACT_BOC_FILE"); bocFile != "" {
		if codeCell, err := loadCodeFromFile(bocFile); err == nil {
			return codeCell, nil
		}
	}

	// Конвертируем hex в байты
	hexBytes, err := hex.DecodeString(DEAL_CONTRACT_CODE_HEX)
	if err != nil {
		return nil, fmt.Errorf("не удалось декодировать hex: %w", err)
	}

	// Пытаемся загрузить как обычный BOC
	codeCell, err := cell.FromBOC(hexBytes)
	if err == nil {
		return codeCell, nil
	}

	// Если не получилось, пробуем multi-root BOC
	cells, err := cell.FromBOCMultiRoot(hexBytes)
	if err == nil && len(cells) > 0 {
		return cells[0], nil
	}

	return nil, fmt.Errorf("не удалось загрузить код из hex: %w", err)
}

// loadCodeFromFile загружает код контракта из файла BOC
func loadCodeFromFile(filePath string) (*cell.Cell, error) {
	fileData, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать файл BOC: %w", err)
	}

	codeCell, err := cell.FromBOC(fileData)
	if err != nil {
		return nil, fmt.Errorf("не удалось десериализовать BOC из файла: %w", err)
	}

	return codeCell, nil
}

// createInitData создает init data cell согласно структуре Deal
func createInitData(config ContractDealData) (*cell.Cell, error) {

	dataCell := cell.BeginCell().
		MustStoreUInt(config.DealID, 64).               // dealId
		MustStoreUInt(uint64(config.StatusMask), 8).    // statusMask (обычно 0 для Pending)
		MustStoreCoins(config.Price.Nano().Uint64()).   // price
		MustStoreCoins(config.Fee.Nano().Uint64()).     // fee
		MustStoreUInt(uint64(config.StartTime), 32).    // startTime
		MustStoreUInt(uint64(config.EndTime), 32).      // endTime
		MustStoreUInt(uint64(config.IncidentTime), 32). // incidentTime
		MustStoreAddr(&config.Advertiser).              // advertiser
		MustStoreAddr(&config.Publisher).               // publisher
		EndCell()

	return dataCell, nil
}

// CheckContractStatus проверяет статус контракта в TON блокчейне через TonAPI
// Возвращает статус контракта (isDeployed, statusMask)
func CheckContractStatus(contractAddress string) (bool, uint8, error) {
	ctx := context.Background()

	// Парсим адрес контракта
	addr, err := ParseAddressString(contractAddress)
	if err != nil {
		return false, 0, fmt.Errorf("неверный адрес контракта: %w", err)
	}

	// Конвертируем адрес в user-friendly формат (testnet bounceable) для TonAPI
	addrStr := addr.Bounce(true).Testnet(true).String()

	// Создаем TonAPI клиент
	client, err := NewTonAPIClient(ctx)
	if err != nil {
		return false, 0, fmt.Errorf("не удалось создать TonAPI клиент: %w", err)
	}

	// Проверяем статус контракта
	state, err := client.CheckContractStatus(ctx, &addr, addrStr)
	if err != nil {
		return false, 0, fmt.Errorf("не удалось проверить статус контракта: %w", err)
	}

	return state.IsDeployed, state.StatusMask, nil
}

// IsContractPaid проверяет, оплачен ли контракт (бит 0 в statusMask)
func IsContractPaid(statusMask uint8) bool {
	return (statusMask & 0x01) != 0
}

// IsContractConfirmed проверяет, подтвержден ли контракт (бит 1 в statusMask)
func IsContractConfirmed(statusMask uint8) bool {
	return (statusMask & 0x02) != 0
}

// GetContractCancelBits возвращает биты отмены (биты 2-3 в statusMask)
// 0b00 - не отменен, действует
// 0b01 - отменен рекламодателем
// 0b10 - отменен из-за просрочки
// 0b11 - отменен издателем
func GetContractCancelBits(statusMask uint8) uint8 {
	return (statusMask & 0x0C) >> 2
}

// IsContractCancelled проверяет, отменен ли контракт (биты 2-3 не равны 0b00)
func IsContractCancelled(statusMask uint8) bool {
	return GetContractCancelBits(statusMask) != 0
}

// IsContractSuccess проверяет, успешно ли завершен контракт (бит 4 в statusMask)
func IsContractSuccess(statusMask uint8) bool {
	return (statusMask & 0x10) != 0
}

// IsContractIncident проверяет, есть ли инцидент (бит 5 в statusMask)
func IsContractIncident(statusMask uint8) bool {
	return (statusMask & 0x20) != 0
}

// IsContractIncidentCompleted проверяет, завершен ли контракт по инциденту (бит 6 в statusMask)
func IsContractIncidentCompleted(statusMask uint8) bool {
	return (statusMask & 0x40) != 0
}

// ParseAddressString парсит строку адреса в address.Address для tonutils-go
// Использует только tonutils-go для парсинга адресов
func ParseAddressString(addrStr string) (address.Address, error) {
	// Парсим адрес используя tonutils-go
	addr, err := address.ParseAddr(addrStr)
	if err != nil {
		return address.Address{}, fmt.Errorf("failed to parse address: %w", err)
	}

	return *addr, nil
}

// ConvertNanoToCoins конвертирует nanotons в tlb.Coins
func ConvertNanoToCoins(nano int64) tlb.Coins {
	return tlb.FromNanoTON(big.NewInt(nano))
}

// ConvertTimeToUnixTimestamp конвертирует время в Unix timestamp
func ConvertTimeToUnixTimestamp(t time.Time) uint32 {
	return uint32(t.Unix())
}
