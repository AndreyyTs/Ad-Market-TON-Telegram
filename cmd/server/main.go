package main

import (
	"log"
	"net/http"
	"os"

	"ad_market/internal/database"
	"ad_market/internal/handlers"
	"ad_market/internal/middleware"
	"ad_market/internal/server"
)

func main() {
	// Инициализируем подключение к базе данных
	if err := database.Ping(); err != nil {
		log.Fatalf("❌ Не удалось подключиться к БД: %v", err)
	}
	defer database.Close()

	// Инициализируем бота, если он доступен
	botBackend := server.InitBot(database.DB)
	if botBackend != nil {
		handlers.InitBot(botBackend)
	}

	// Настраиваем маршруты
	mux := http.NewServeMux()
	setupRoutes(mux)

	// Проверяем наличие SSL сертификатов
	certFile := os.Getenv("SSL_CERT")
	keyFile := os.Getenv("SSL_KEY")
	
	// Автоматический поиск SSL сертификатов для домена
	domain := os.Getenv("DOMAIN")
	if certFile == "" {
		certFile = findCertFile(domain)
	}
	if keyFile == "" {
		keyFile = findKeyFile(domain)
	}

	hasCert, hasKey := checkCertificates(certFile, keyFile)

	// Запускаем сервер
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Если сертификаты найдены, запускаем HTTPS сервер
	if hasCert && hasKey {
		log.Printf("✅ SSL сертификаты найдены: %s, %s", certFile, keyFile)
		log.Printf("🚀 HTTPS сервер запущен на :%s", port)
		if domain != "" {
			log.Printf("🌐 Доступен по адресу: https://%s", domain)
		} else {
			log.Printf("🌐 Доступен по адресу: https://localhost:%s", port)
		}
		log.Fatal(http.ListenAndServeTLS("0.0.0.0:"+port, certFile, keyFile, mux))
	}

	// Если сертификатов нет, запускаем HTTP сервер
	if port == "443" {
		port = "8080"
	}
	log.Printf("⚠️  SSL сертификаты не найдены, запуск HTTP на порту %s", port)
	log.Printf("🌐 Доступен по адресу: http://localhost:%s", port)
	log.Fatal(http.ListenAndServe("0.0.0.0:"+port, mux))
}

func setupRoutes(mux *http.ServeMux) {
	// Создаем handler'ы
	authHandler := handlers.NewAuthHandler(database.DB)
	draftsHandler := handlers.NewDraftsHandler()
	channelsHandler := handlers.NewChannelsHandler()
	postsHandler := handlers.NewPostsHandler(handlers.GetBot())
	contractsHandler := handlers.NewContractsHandler()

	// Статические файлы
	mux.HandleFunc("/tonconnect-manifest.json", handlers.ServeManifest)
	mux.HandleFunc("/icon.png", handlers.ServeIcon)
	mux.HandleFunc("/", handlers.ServeIndex)

	// API для аутентификации
	mux.HandleFunc("/api/auth/payload", middleware.CORSMiddleware(authHandler.GeneratePayload))
	mux.HandleFunc("/api/auth/verify", middleware.CORSMiddleware(authHandler.VerifyWallet))
	mux.HandleFunc("/api/auth/check", middleware.CORSMiddleware(authHandler.CheckToken))
	mux.HandleFunc("/api/auth/secret", middleware.CORSMiddleware(authHandler.GetSecretKey))
	mux.HandleFunc("/api/wallet/users", middleware.CORSMiddleware(middleware.Authenticate(authHandler.GetWalletUsers)))
	mux.HandleFunc("/api/wallet/users/ban", middleware.CORSMiddleware(authHandler.BanWalletUser))

	// API для черновиков
	mux.HandleFunc("/drafts_posts", middleware.CORSMiddleware(middleware.Authenticate(draftsHandler.GetDraftsByWallet)))

	// API для каналов
	mux.HandleFunc("/mychannels", middleware.CORSMiddleware(middleware.Authenticate(channelsHandler.GetMyChannels)))
	mux.HandleFunc("/externalchannels", middleware.CORSMiddleware(middleware.Authenticate(channelsHandler.GetExternalChannels)))

	// API для постов
	mux.HandleFunc("/posts", middleware.CORSMiddleware(middleware.Authenticate(postsHandler.CreatePost)))
	mux.HandleFunc("/myposts", middleware.CORSMiddleware(middleware.Authenticate(postsHandler.GetMyPosts)))
	mux.HandleFunc("/posts/cancel/", middleware.CORSMiddleware(middleware.Authenticate(postsHandler.CancelPost)))
	mux.HandleFunc("/posts/approve/", middleware.CORSMiddleware(middleware.Authenticate(postsHandler.ApprovePost)))
	mux.HandleFunc("/posts/pay/", middleware.CORSMiddleware(middleware.Authenticate(postsHandler.PayPost)))
	mux.HandleFunc("/posts/confirm/", middleware.CORSMiddleware(middleware.Authenticate(postsHandler.ConfirmPost)))
	mux.HandleFunc("/posts/send-draft/", middleware.CORSMiddleware(middleware.Authenticate(postsHandler.SendPostDraftToChannelOwner)))

	// API для контрактов
	mux.HandleFunc("/contracts/generate-deploy/", middleware.CORSMiddleware(middleware.Authenticate(contractsHandler.GenerateDeployURL)))
	mux.HandleFunc("/contracts/confirm/", middleware.CORSMiddleware(middleware.Authenticate(contractsHandler.ConfirmContract)))
	mux.HandleFunc("/contracts/check-status/", middleware.CORSMiddleware(middleware.Authenticate(contractsHandler.CheckContractStatus)))
	mux.HandleFunc("/contracts/post/", middleware.CORSMiddleware(middleware.Authenticate(contractsHandler.GetContractByPostID)))
	mux.HandleFunc("/contracts/data/", middleware.CORSMiddleware(middleware.Authenticate(contractsHandler.GetContractData)))
}

func checkCertificates(certFile, keyFile string) (bool, bool) {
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
