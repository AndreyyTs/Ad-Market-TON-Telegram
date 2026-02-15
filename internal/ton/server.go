package ton

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

// TonProof - структура для ton_proof
type TonProof struct {
	Address   string `json:"address"`
	Domain    string `json:"domain"`
	Signature string `json:"signature"`
	Payload   string `json:"payload"`
	StateInit string `json:"state_init,omitempty"`
	PublicKey string `json:"public_key,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

var (
	tonProofSecret string
	payloads       = make(map[string]time.Time)
	payloadsMutex  sync.RWMutex
	payloadTTL     = 600 * time.Second // 10 минут
)

func init() {
	tonProofSecret = os.Getenv("TON_PROOF_SECRET")
	if tonProofSecret == "" {
		tonProofSecret = "default-secret-key-change-in-production"
	}
	log.Println("✅ TonProof сервер инициализирован")
}

// GeneratePayload генерирует новый payload для ton_proof
func GeneratePayload() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	payload := base64.URLEncoding.EncodeToString(bytes)

	payloadsMutex.Lock()
	payloads[payload] = time.Now()
	payloadsMutex.Unlock()

	// Очищаем старые payloads
	go func() {
		payloadsMutex.Lock()
		defer payloadsMutex.Unlock()
		now := time.Now()
		for p, t := range payloads {
			if now.Sub(t) > payloadTTL {
				delete(payloads, p)
			}
		}
	}()

	return payload, nil
}

// CheckPayload проверяет, что payload валиден и не истек
func CheckPayload(payload string) bool {
	payloadsMutex.RLock()
	defer payloadsMutex.RUnlock()

	t, exists := payloads[payload]
	if !exists {
		log.Printf("⚠️ Payload не найден в кэше: %s (всего payloads в кэше: %d)", payload[:min(20, len(payload))]+"...", len(payloads))
		// Выводим первые несколько payloads для отладки
		if len(payloads) > 0 {
			count := 0
			for p := range payloads {
				if count < 3 {
					log.Printf("  Пример payload из кэша: %s", p[:min(20, len(p))]+"...")
					count++
				}
			}
		}
		return false
	}

	if time.Since(t) > payloadTTL {
		log.Printf("⚠️ Payload истек: %s (возраст: %v)", payload[:min(20, len(payload))]+"...", time.Since(t))
		return false
	}

	log.Printf("✅ Payload найден и валиден: %s", payload[:min(20, len(payload))]+"...")
	// Удаляем использованный payload
	delete(payloads, payload)
	return true
}

// min возвращает минимум из двух чисел
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// CheckProof проверяет ton_proof
func CheckProof(proof *TonProof, domain string) (bool, error) {
	// Проверяем payload
	if !CheckPayload(proof.Payload) {
		log.Printf("⚠️ Payload не найден или истек: %s", proof.Payload)
		return false, fmt.Errorf("invalid or expired payload")
	}

	// Проверяем домен
	if domain != "" && proof.Domain != domain {
		log.Printf("⚠️ Домен не совпадает: получен %s, ожидается %s", proof.Domain, domain)
		return false, fmt.Errorf("domain mismatch: got %s, expected %s", proof.Domain, domain)
	}

	// Парсим адрес (поддерживаем raw формат workchain:hash)
	var addr *address.Address
	var err error
	if strings.Contains(proof.Address, ":") {
		// Raw формат: workchain:hash_hex
		addr, err = parseRawAddress(proof.Address)
		if err != nil {
			log.Printf("❌ Ошибка парсинга raw адреса: %v", err)
			return false, fmt.Errorf("invalid address format: %w", err)
		}
	} else {
		// User-friendly формат
		addr, err = address.ParseAddr(proof.Address)
		if err != nil {
			log.Printf("❌ Ошибка парсинга адреса: %v", err)
			return false, fmt.Errorf("invalid address format: %w", err)
		}
	}

	// Декодируем подпись (пробуем сначала стандартный base64, потом URL encoding)
	var signature []byte
	signature, err = base64.StdEncoding.DecodeString(proof.Signature)
	if err != nil {
		// Пробуем URL encoding
		signature, err = base64.URLEncoding.DecodeString(proof.Signature)
		if err != nil {
			log.Printf("❌ Ошибка декодирования подписи: %v", err)
			return false, fmt.Errorf("invalid signature encoding: %w", err)
		}
	}
	if len(signature) != 64 {
		log.Printf("❌ Неверная длина подписи: %d, ожидается 64", len(signature))
		return false, fmt.Errorf("invalid signature length: got %d, expected 64", len(signature))
	}

	// Получаем публичный ключ
	var publicKey []byte
	if proof.PublicKey != "" {
		publicKey, err = base64.StdEncoding.DecodeString(proof.PublicKey)
		if err != nil {
			// Пробуем URL encoding
			publicKey, err = base64.URLEncoding.DecodeString(proof.PublicKey)
			if err != nil {
				log.Printf("❌ Ошибка декодирования публичного ключа: %v", err)
				return false, fmt.Errorf("invalid public_key encoding: %w", err)
			}
		}
		if len(publicKey) != 32 {
			log.Printf("❌ Неверная длина публичного ключа: %d, ожидается 32", len(publicKey))
			return false, fmt.Errorf("invalid public_key length: got %d, expected 32", len(publicKey))
		}
	} else if proof.StateInit != "" {
		// Извлекаем публичный ключ из state_init используя tonutils-go
		publicKey, err = extractPublicKeyFromStateInit(proof.StateInit)
		if err != nil {
			log.Printf("❌ Ошибка извлечения публичного ключа из state_init: %v", err)
			return false, fmt.Errorf("failed to extract public key from state_init: %w", err)
		}
	} else {
		log.Printf("❌ Отсутствует public_key и state_init")
		return false, fmt.Errorf("public_key or state_init is required")
	}

	// Формируем сообщение для проверки
	log.Printf("🔍 Формируем сообщение для проверки: domain=%s, timestamp=%d, payload=%s", proof.Domain, proof.Timestamp, proof.Payload[:min(20, len(proof.Payload))]+"...")
	message := buildProofMessage(addr, proof.Domain, proof.Timestamp, proof.Payload)
	log.Printf("🔍 Сообщение сформировано, длина: %d байт", len(message))

	// Проверяем подпись
	valid := ed25519.Verify(publicKey, message, signature)
	if !valid {
		log.Printf("❌ Подпись не прошла проверку Ed25519")
		log.Printf("🔍 Публичный ключ: %x", publicKey)
		log.Printf("🔍 Подпись: %x", signature)
		log.Printf("🔍 Сообщение: %x", message)
		return false, fmt.Errorf("signature verification failed")
	}

	log.Printf("✅ ton_proof успешно проверен")
	return true, nil
}

// buildProofMessage строит сообщение для проверки подписи
func buildProofMessage(addr *address.Address, domain string, timestamp int64, payload string) []byte {
	// Формируем сообщение согласно спецификации TON Connect
	// message = utf8_encode("ton-proof-item-v2/") ++ Address ++ AppDomain ++ Timestamp ++ Payload

	prefix := []byte("ton-proof-item-v2/")

	// Address: 32-bit workchain (big-endian) + 256-bit hash (big-endian)
	addrBytes := make([]byte, 36)
	binary.BigEndian.PutUint32(addrBytes[0:4], uint32(addr.Workchain()))
	copy(addrBytes[4:36], addr.Data())

	// AppDomain: length (32-bit little-endian) + domain bytes
	domainBytes := []byte(domain)
	domainLen := make([]byte, 4)
	binary.LittleEndian.PutUint32(domainLen, uint32(len(domainBytes)))

	// Timestamp: 64-bit little-endian
	timestampBytes := make([]byte, 8)
	binary.LittleEndian.PutUint64(timestampBytes, uint64(timestamp))

	// Payload: строка
	payloadBytes := []byte(payload)

	message := append(prefix, addrBytes...)
	message = append(message, domainLen...)
	message = append(message, domainBytes...)
	message = append(message, timestampBytes...)
	message = append(message, payloadBytes...)

	// Хешируем согласно спецификации
	// sha256(0xffff ++ utf8_encode("ton-connect") ++ sha256(message))
	tonConnectPrefix := []byte{0xff, 0xff}
	tonConnectBytes := []byte("ton-connect")
	messageHash := sha256.Sum256(message)

	finalMessage := append(tonConnectPrefix, tonConnectBytes...)
	finalMessage = append(finalMessage, messageHash[:]...)

	finalHash := sha256.Sum256(finalMessage)
	return finalHash[:]
}

// extractPublicKeyFromStateInit извлекает публичный ключ из state_init используя tonutils-go
func extractPublicKeyFromStateInit(stateInitBase64 string) ([]byte, error) {
	// Декодируем base64
	stateInitBytes, err := base64.StdEncoding.DecodeString(stateInitBase64)
	if err != nil {
		return nil, err
	}

	// Парсим BOC
	cell, err := cell.FromBOC(stateInitBytes)
	if err != nil {
		return nil, err
	}

	// Парсим StateInit
	var stateInit tlb.StateInit
	err = tlb.LoadFromCell(&stateInit, cell.BeginParse())
	if err != nil {
		return nil, err
	}

	// Извлекаем публичный ключ из data
	// Упрощенная версия - для разных версий кошельков нужно разное извлечение
	// Для простоты берем первые 32 байта из data
	if stateInit.Data == nil {
		return nil, fmt.Errorf("state_init data is empty")
	}

	dataSlice := stateInit.Data.BeginParse()
	// Пропускаем seqno (32 бита) и берем публичный ключ (256 бит = 32 байта)
	dataSlice.MustLoadUInt(32)                // seqno
	publicKey := dataSlice.MustLoadSlice(256) // public key

	return publicKey, nil
}

// GetTonProofSecret возвращает секрет для ton_proof
func GetTonProofSecret() string {
	return tonProofSecret
}

// parseRawAddress парсит адрес в raw формате (workchain:hash_hex)
func parseRawAddress(rawAddr string) (*address.Address, error) {
	parts := strings.Split(rawAddr, ":")
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid raw address format: expected workchain:hash")
	}

	// Парсим workchain
	workchain, err := strconv.ParseInt(parts[0], 10, 32)
	if err != nil {
		return nil, fmt.Errorf("invalid workchain: %w", err)
	}

	// Декодируем hash из hex
	hash, err := hex.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid hash hex: %w", err)
	}
	if len(hash) != 32 {
		return nil, fmt.Errorf("invalid hash length: expected 32 bytes, got %d", len(hash))
	}

	// Определяем флаги: 0x11 = bounceable mainnet, 0x51 = bounceable testnet
	// workchain -1 всегда testnet, workchain 0 может быть и mainnet и testnet
	// Для workchain 0 используем testnet флаги (так как приложение настроено на testnet)
	flags := byte(0x51) // bounceable testnet по умолчанию
	if workchain == -1 {
		flags = 0x51 // bounceable testnet
	} else if workchain == 0 {
		flags = 0x51 // bounceable testnet (приложение настроено на testnet)
	} else {
		flags = 0x11 // bounceable mainnet для других workchain
	}

	// Создаем адрес
	addr := address.NewAddress(flags, byte(workchain), hash)
	return addr, nil
}
