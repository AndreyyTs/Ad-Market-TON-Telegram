package bot

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// BotBackend представляет Telegram бота и управляет его жизненным циклом
type BotBackend struct {
	bot       *tgbotapi.BotAPI // API клиент Telegram бота
	db        *sql.DB           // Подключение к базе данных
	photosDir string            // Директория для сохранения фотографий
	stopChan  chan struct{}     // Канал для остановки бота
	wg        sync.WaitGroup    // Группа ожидания для горутин

	// Состояние для обработки медиа-групп (несколько фото в одном сообщении)
	mediaGroups   map[string][]*tgbotapi.Message
	mediaGroupsMu sync.RWMutex

	// Отслеживание обрабатываемых медиа-групп (чтобы не обрабатывать дважды)
	processingGroups   map[string]bool
	processingGroupsMu sync.RWMutex

	// Отслеживание уже сохраненных медиа-групп (чтобы не сохранять дважды)
	savedGroups   map[string]bool
	savedGroupsMu sync.RWMutex

	// Состояние ожидания черновиков от пользователей
	waitingForDraft   map[int64]bool
	waitingForDraftMu sync.RWMutex

	// Состояние ожидания username канала от пользователей
	waitingForChannelUsername map[int64]bool
	waitingForChannelMu       sync.RWMutex

	// Состояние ожидания secret_key для подключения кошелька
	waitingForSecretKey map[int64]bool
	waitingForSecretKeyMu sync.RWMutex
}

// NewBotBackend создает новый экземпляр Telegram бота
func NewBotBackend(token string, db *sql.DB) (*BotBackend, error) {
	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, fmt.Errorf("failed to create bot: %w", err)
	}

	log.Printf("✅ Бот авторизован: %s", bot.Self.UserName)

	// Создаем папку для фото
	photosDir := "photos"
	if err := os.MkdirAll(photosDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create photos directory: %w", err)
	}
	log.Printf("📁 Фото будут сохраняться в: %s", photosDir)

	return &BotBackend{
		bot:                       bot,
		db:                        db,
		photosDir:                 photosDir,
		mediaGroups:               make(map[string][]*tgbotapi.Message),
		processingGroups:          make(map[string]bool),
		savedGroups:               make(map[string]bool),
		waitingForDraft:           make(map[int64]bool),
		waitingForChannelUsername: make(map[int64]bool),
		waitingForSecretKey:       make(map[int64]bool),
		stopChan:                  make(chan struct{}),
	}, nil
}

// Start запускает бота и начинает обработку обновлений от Telegram
func (bb *BotBackend) Start() error {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bb.bot.GetUpdatesChan(u)

	log.Println("🤖 Бот запущен и ожидает обновлений...")

	// Запускаем фоновую джобу для проверки админ-прав в каналах
	bb.wg.Add(1)
	go bb.checkAdminRightsJob()

	// Запускаем фоновую джобу для публикации постов по расписанию
	bb.wg.Add(1)
	go bb.postsPublishingJob()

	// Основной цикл обработки обновлений
	for {
		select {
		case <-bb.stopChan:
			log.Println("🛑 Остановка бота...")
			return nil
		case update := <-updates:
			bb.handleUpdate(&update)
		}
	}
}

// Stop корректно останавливает бота и все фоновые задачи
func (bb *BotBackend) Stop() {
	close(bb.stopChan)
	bb.wg.Wait()
	log.Println("✅ Бот остановлен")
}

// GetBot возвращает API клиент Telegram бота
func (bb *BotBackend) GetBot() *tgbotapi.BotAPI {
	return bb.bot
}

// GetDB возвращает подключение к базе данных
func (bb *BotBackend) GetDB() *sql.DB {
	return bb.db
}

// GetPhotosDir возвращает путь к директории с фотографиями
func (bb *BotBackend) GetPhotosDir() string {
	return bb.photosDir
}
