package ton

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

// DecodedDeployURL содержит декодированные параметры из deploy URL
type DecodedDeployURL struct {
	ContractAddress string                 `json:"contract_address"`
	ContractNetwork string                 `json:"contract_network"` // "mainnet" или "testnet"
	CalculatedAddress string               `json:"calculated_address"` // вычисленный адрес из StateInit
	Amount          uint64                 `json:"amount"`          // в nanotons
	AmountTON       string                 `json:"amount_ton"`      // в TON
	StateInit       *DecodedStateInit      `json:"state_init"`
	Body            *DecodedBody           `json:"body"`
}

// DecodedStateInit содержит декодированный StateInit
type DecodedStateInit struct {
	Code *DecodedCell `json:"code"`
	Data *DecodedData `json:"data"`
}

// DecodedCell содержит информацию о cell
type DecodedCell struct {
	Hex      string `json:"hex"`
	Bits     int    `json:"bits"`
	Refs     int    `json:"refs"`
	DataSize int    `json:"data_size"`
}

// DecodedData содержит декодированные данные контракта
type DecodedData struct {
	DealID       uint64          `json:"deal_id"`
	StatusMask   uint8           `json:"status_mask"`
	Price        uint64          `json:"price"`         // в nanotons
	PriceTON     string          `json:"price_ton"`    // в TON
	Fee          uint64          `json:"fee"`          // в nanotons
	FeeTON       string          `json:"fee_ton"`      // в TON
	StartTime    uint32          `json:"start_time"`
	StartTimeStr string          `json:"start_time_str"`
	EndTime      uint32          `json:"end_time"`
	EndTimeStr   string          `json:"end_time_str"`
	IncidentTime uint32          `json:"incident_time"`
	IncidentTimeStr string       `json:"incident_time_str"`
	Advertiser   string          `json:"advertiser"`
	Publisher    string          `json:"publisher"`
}

// DecodedBody содержит декодированный body сообщения
type DecodedBody struct {
	Opcode uint32 `json:"opcode"`
	OpcodeHex string `json:"opcode_hex"`
	OpcodeName string `json:"opcode_name"`
}

// DecodeDeployURL декодирует ton://transfer URL и извлекает все параметры
func DecodeDeployURL(deployURL string) (*DecodedDeployURL, error) {
	// Парсим URL
	parsedURL, err := url.Parse(deployURL)
	if err != nil {
		return nil, fmt.Errorf("не удалось распарсить URL: %w", err)
	}

	// Извлекаем адрес контракта из пути
	contractAddr := parsedURL.Path
	if len(contractAddr) > 0 && contractAddr[0] == '/' {
		contractAddr = contractAddr[1:]
	}
	
	// Если адрес в формате VAR:..., преобразуем его в user-friendly формат
	var isTestnetFromAddr bool
	if strings.HasPrefix(contractAddr, "VAR:") {
		// Парсим raw формат: VAR:91ffffffff00000100...
		// Формат: VAR:flags(hex)workchain(hex)hash(hex)
		rawAddr := contractAddr[4:] // убираем "VAR:"
		
		// Пробуем парсить через address.ParseAddr
		// Но сначала нужно преобразовать в формат workchain:hash
		if len(rawAddr) >= 10 {
			flagsHex := rawAddr[0:2]
			workchainHex := rawAddr[2:10]
			hashHex := rawAddr[10:]
			
			// Парсим workchain
			var workchain int32
			if workchainHex == "ffffffff" {
				workchain = -1
				isTestnetFromAddr = true
			} else {
				// Парсим как обычное число (знаковое)
				if wc, err := strconv.ParseInt(workchainHex, 16, 32); err == nil {
					workchain = int32(wc)
					if workchain == -1 {
						isTestnetFromAddr = true
					}
				}
			}
			
			// Парсим hash
			hash, err := hex.DecodeString(hashHex)
			if err == nil && len(hash) == 32 {
				// Парсим flags
				flags, err := strconv.ParseUint(flagsHex, 16, 8)
				if err == nil {
					// Если workchain -1, но flags 0x91 (mainnet), меняем на 0xB1 (testnet)
					if workchain == -1 && flags == 0x91 {
						flags = 0xB1 // bounceable testnet
					}
					// Создаем адрес и форматируем в user-friendly формат
					addr := address.NewAddressVar(byte(flags), workchain, 256, hash)
					// Используем методы .Bounce() и .Testnet() для форматирования
					contractAddr = addr.Bounce(true).Testnet(isTestnetFromAddr).String()
				}
			}
		}
	}

	// Извлекаем параметры
	query := parsedURL.Query()
	
	// amount
	amountStr := query.Get("amount")
	amount, err := strconv.ParseUint(amountStr, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("неверный amount: %w", err)
	}

	// init (StateInit в base64)
	initBase64 := query.Get("init")
	if initBase64 == "" {
		return nil, fmt.Errorf("отсутствует параметр init")
	}

	// bin (body в base64)
	binBase64 := query.Get("bin")
	if binBase64 == "" {
		return nil, fmt.Errorf("отсутствует параметр bin")
	}

	// Декодируем init (StateInit)
	initData, err := base64.RawURLEncoding.DecodeString(initBase64)
	if err != nil {
		// Пробуем обычный base64
		initData, err = base64.StdEncoding.DecodeString(initBase64)
		if err != nil {
			return nil, fmt.Errorf("не удалось декодировать init base64: %w", err)
		}
	}

	initCell, err := cell.FromBOC(initData)
	if err != nil {
		return nil, fmt.Errorf("не удалось загрузить init BOC: %w", err)
	}

	// Парсим StateInit
	stateInit, err := parseStateInit(initCell)
	if err != nil {
		return nil, fmt.Errorf("не удалось распарсить StateInit: %w", err)
	}

	// Декодируем bin (body)
	binData, err := base64.RawURLEncoding.DecodeString(binBase64)
	if err != nil {
		binData, err = base64.StdEncoding.DecodeString(binBase64)
		if err != nil {
			return nil, fmt.Errorf("не удалось декодировать bin base64: %w", err)
		}
	}

	bodyCell, err := cell.FromBOC(binData)
	if err != nil {
		return nil, fmt.Errorf("не удалось загрузить bin BOC: %w", err)
	}

	body, err := parseBody(bodyCell)
	if err != nil {
		return nil, fmt.Errorf("не удалось распарсить body: %w", err)
	}

	// Конвертируем amount в TON
	amountTON := fmt.Sprintf("%.9f", float64(amount)/1e9)

	// Определяем сеть по адресу контракта
	// Если адрес начинается с 'k' или '0', это testnet
	// Если адрес начинается с 'E' или 'U', это mainnet
	// Также учитываем isTestnetFromAddr из парсинга VAR: формата
	contractNetwork := "mainnet"
	if isTestnetFromAddr {
		contractNetwork = "testnet"
	} else if len(contractAddr) > 0 {
		firstChar := contractAddr[0]
		if firstChar == 'k' || firstChar == '0' {
			contractNetwork = "testnet"
		}
	}
	
	// Вычисляем адрес контракта из StateInit для сравнения
	// Нужно извлечь code и data из StateInit
	var calculatedAddr string
	if stateInit.Code != nil && stateInit.Data != nil {
		// Парсим StateInit cell для получения code и data
		stateInitParser := initCell.BeginParse()
		stateInitParser.MustLoadBoolBit() // split_depth
		stateInitParser.MustLoadBoolBit() // special
		codePresent := stateInitParser.MustLoadBoolBit()
		var codeCell *cell.Cell
		if codePresent {
			codeSlice := stateInitParser.MustLoadRef()
			codeCell, _ = codeSlice.ToCell()
		}
		dataPresent := stateInitParser.MustLoadBoolBit()
		var dataCell *cell.Cell
		if dataPresent {
			dataSlice := stateInitParser.MustLoadRef()
			dataCell, _ = dataSlice.ToCell()
		}
		
		if codeCell != nil && dataCell != nil {
			// Вычисляем адрес контракта
			// ВСЕГДА используем workchain 0 для вычисления адреса
			// Но применяем testnet флаги при форматировании, если это testnet
			workchain := 0
			
			// Используем tlb.StateInit для вычисления адреса
			stateInitForCalc := &tlb.StateInit{
				Code: codeCell,
				Data: dataCell,
			}
			calcAddr := stateInitForCalc.CalcAddress(workchain)
			
			// Форматируем адрес в user-friendly формат используя методы .Bounce() и .Testnet()
			// Адрес будет иметь workchain 0, но с testnet флагами (начинается с 'k'), если это testnet
			calculatedAddr = calcAddr.Bounce(true).Testnet(contractNetwork == "testnet").String()
		}
	}

	return &DecodedDeployURL{
		ContractAddress: contractAddr,
		ContractNetwork: contractNetwork,
		CalculatedAddress: calculatedAddr,
		Amount:          amount,
		AmountTON:       amountTON,
		StateInit:       stateInit,
		Body:            body,
	}, nil
}

// parseStateInit парсит StateInit из cell
func parseStateInit(stateInitCell *cell.Cell) (*DecodedStateInit, error) {
	parser := stateInitCell.BeginParse()

	// Читаем split_depth (1 bit)
	_, err := parser.LoadBoolBit()
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения split_depth: %w", err)
	}

	// Читаем special (1 bit)
	_, err = parser.LoadBoolBit()
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения special: %w", err)
	}

	// Читаем code (1 bit - present/absent)
	codePresent, err := parser.LoadBoolBit()
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения code flag: %w", err)
	}

	var codeCell *cell.Cell
	if codePresent {
		codeSlice := parser.MustLoadRef()
		codeCell, _ = codeSlice.ToCell()
	}

	// Читаем data (1 bit - present/absent)
	dataPresent, err := parser.LoadBoolBit()
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения data flag: %w", err)
	}

	var dataCell *cell.Cell
	if dataPresent {
		dataSlice := parser.MustLoadRef()
		dataCell, _ = dataSlice.ToCell()
	}

	// Читаем library (1 bit)
	_, err = parser.LoadBoolBit()
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения library flag: %w", err)
	}

	result := &DecodedStateInit{}

	if codeCell != nil {
		bocBytes := codeCell.ToBOC()
		result.Code = &DecodedCell{
			Hex:      hex.EncodeToString(bocBytes),
			Bits:     int(codeCell.BitsSize()),
			Refs:     int(codeCell.RefsNum()),
			DataSize: len(bocBytes),
		}
	}

	if dataCell != nil {
		decodedData, err := parseDealData(dataCell)
		if err != nil {
			return nil, err
		}
		result.Data = decodedData
	}

	return result, nil
}

// parseDealData парсит данные контракта Deal из data cell
func parseDealData(dataCell *cell.Cell) (*DecodedData, error) {
	parser := dataCell.BeginParse()

	// dealId: uint64
	dealID := parser.MustLoadUInt(64)

	// statusMask: uint8
	statusMask := uint8(parser.MustLoadUInt(8))

	// price: coins (LoadCoins возвращает nanotons как uint64)
	priceUint64 := parser.MustLoadCoins()

	// fee: coins (LoadCoins возвращает nanotons как uint64)
	feeUint64 := parser.MustLoadCoins()

	// startTime: uint32
	startTimeUint32 := uint32(parser.MustLoadUInt(32))

	// endTime: uint32
	endTimeUint32 := uint32(parser.MustLoadUInt(32))

	// incidentTime: uint32
	incidentTimeUint32 := uint32(parser.MustLoadUInt(32))

	// advertiser: address
	// Используем MustLoadAddr() для чтения адреса, как это делается в tonutils-go
	var advertiserStr string
	var publisherStr string
	
	var advertiserAddr *address.Address
	advertiserAddr = parser.MustLoadAddr()
	if advertiserAddr.IsAddrNone() {
		advertiserStr = "None"
	} else {
		// Получаем строковое представление адреса
		advertiserStr = advertiserAddr.String()
	}

	// publisher: address
	var publisherAddr *address.Address
	publisherAddr = parser.MustLoadAddr()
	if publisherAddr.IsAddrNone() {
		publisherStr = "None"
	} else {
		publisherStr = publisherAddr.String()
	}

	// Конвертируем значения
	priceTON := fmt.Sprintf("%.9f", float64(priceUint64)/1e9)
	feeTON := fmt.Sprintf("%.9f", float64(feeUint64)/1e9)

	return &DecodedData{
		DealID:         dealID,
		StatusMask:     statusMask,
		Price:          priceUint64,
		PriceTON:       priceTON,
		Fee:            feeUint64,
		FeeTON:         feeTON,
		StartTime:      startTimeUint32,
		StartTimeStr:   time.Unix(int64(startTimeUint32), 0).Format(time.RFC3339),
		EndTime:        endTimeUint32,
		EndTimeStr:     time.Unix(int64(endTimeUint32), 0).Format(time.RFC3339),
		IncidentTime:   incidentTimeUint32,
		IncidentTimeStr: fmt.Sprintf("%d seconds (%s)", incidentTimeUint32, time.Duration(incidentTimeUint32)*time.Second),
		Advertiser:     advertiserStr,
		Publisher:      publisherStr,
	}, nil
}

// parseBody парсит body сообщения
func parseBody(bodyCell *cell.Cell) (*DecodedBody, error) {
	parser := bodyCell.BeginParse()

	// Читаем opcode (32 бита)
	opcodeUint32 := uint32(parser.MustLoadUInt(32))
	opcodeHex := fmt.Sprintf("0x%08x", opcodeUint32)

	// Определяем название opcode
	opcodeName := getOpcodeName(opcodeUint32)

	return &DecodedBody{
		Opcode:    opcodeUint32,
		OpcodeHex: opcodeHex,
		OpcodeName: opcodeName,
	}, nil
}

// getOpcodeName возвращает название opcode
func getOpcodeName(opcode uint32) string {
	switch opcode {
	case 0x7e8764ef:
		return "InitDeal"
	default:
		return "Unknown"
	}
}
