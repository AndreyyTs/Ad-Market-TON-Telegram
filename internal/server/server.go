package server

import (
	"crypto/tls"
	"database/sql"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"ad_market/internal/bot"
)

// Config содержит конфигурацию сервера
type Config struct {
	Port     string // Порт для прослушивания
	CertFile string // Путь к SSL сертификату
	KeyFile  string // Путь к SSL ключу
}

// NewConfig создает новую конфигурацию сервера из переменных окружения
func NewConfig() *Config {
	cfg := &Config{
		Port:     os.Getenv("PORT"),
		CertFile: os.Getenv("SSL_CERT"),
		KeyFile:  os.Getenv("SSL_KEY"),
	}

	if cfg.Port == "" {
		cfg.Port = "443"
	}

	// Автоматический поиск SSL сертификатов для домена
	domain := os.Getenv("DOMAIN")
	if cfg.CertFile == "" {
		cfg.CertFile = findCertFile(domain)
	}
	if cfg.KeyFile == "" {
		cfg.KeyFile = findKeyFile(domain)
	}

	return cfg
}


// CheckCertificates проверяет наличие SSL сертификатов
func CheckCertificates(certFile, keyFile string) (bool, bool) {
	var certErr, keyErr error

	if certFile != "" {
		_, certErr = os.Stat(certFile)
		if certErr != nil {
			log.Printf("ℹ️  SSL сертификат не найден: %s (%v)", certFile, certErr)
		}
	}

	if keyFile != "" {
		_, keyErr = os.Stat(keyFile)
		if keyErr != nil {
			log.Printf("ℹ️  SSL ключ не найден: %s (%v)", keyFile, keyErr)
		}
	}

	return certErr == nil, keyErr == nil
}

// StartHTTPSServer запускает HTTPS сервер
func StartHTTPSServer(cfg *Config) error {
	domain := os.Getenv("DOMAIN")
	log.Printf("✅ SSL сертификаты найдены: %s, %s", cfg.CertFile, cfg.KeyFile)
	log.Printf("🚀 Запуск HTTPS сервера на порту %s", cfg.Port)

	if domain != "" {
		log.Printf("🌐 Доступен по адресу: https://%s", domain)
	} else {
		log.Printf("🌐 Доступен по адресу: https://localhost:%s", cfg.Port)
	}

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		// Отключаем логирование TLS ошибок от ботов
		ErrorLog: log.New(io.Discard, "", 0),
	}

	log.Printf("📡 HTTPS сервер запущен и слушает на порту %s", cfg.Port)
	return server.ListenAndServeTLS(cfg.CertFile, cfg.KeyFile)
}

// StartHTTPServer запускает HTTP сервер
func StartHTTPServer(cfg *Config) error {
	// Если порт был 443 (стандартный HTTPS), меняем на 8080 для HTTP
	if cfg.Port == "443" {
		cfg.Port = "8080"
	}

	log.Printf("⚠️  SSL сертификаты не найдены, запуск HTTP на порту %s", cfg.Port)
	log.Printf("🌐 Доступен по адресу: http://localhost:%s", cfg.Port)
	log.Printf("💡 Для HTTPS настройте SSL и укажите DOMAIN в .env")
	log.Printf("📡 HTTP сервер запущен и слушает на порту %s", cfg.Port)
	log.Printf("🔍 Проверьте доступность: curl http://localhost:%s", cfg.Port)

	return http.ListenAndServe(":"+cfg.Port, nil)
}

// findCertFile ищет SSL сертификат в стандартных местах
func findCertFile(domain string) string {
	// Проверяем папку проекта
	if _, err := os.Stat("certs/fullchain.pem"); err == nil {
		return "certs/fullchain.pem"
	}
	// Проверяем стандартное место Let's Encrypt
	if domain != "" {
		certPath := "/etc/letsencrypt/live/" + domain + "/fullchain.pem"
		if _, err := os.Stat(certPath); err == nil {
			return certPath
		}
	}
	return ""
}

// findKeyFile ищет SSL ключ в стандартных местах
func findKeyFile(domain string) string {
	// Проверяем папку проекта
	if _, err := os.Stat("certs/privkey.pem"); err == nil {
		return "certs/privkey.pem"
	}
	// Проверяем стандартное место Let's Encrypt
	if domain != "" {
		keyPath := "/etc/letsencrypt/live/" + domain + "/privkey.pem"
		if _, err := os.Stat(keyPath); err == nil {
			return keyPath
		}
	}
	return ""
}

// InitBot инициализирует и запускает Telegram бота, если указан токен
func InitBot(db *sql.DB) *bot.BotBackend {
	botToken := os.Getenv("TELEGRAM_BOT_TOKEN")
	if botToken == "" {
		return nil
	}

	botBackend, err := bot.NewBotBackend(botToken, db)
	if err != nil {
		log.Fatalf("❌ Не удалось инициализировать бота: %v", err)
		return nil
	}

	// Запускаем бота в отдельной горутине
	go func() {
		if err := botBackend.Start(); err != nil {
			log.Fatalf("❌ Ошибка работы бота: %v", err)
		}
	}()
	log.Println("✅ Telegram бот запущен")
	return botBackend
}
