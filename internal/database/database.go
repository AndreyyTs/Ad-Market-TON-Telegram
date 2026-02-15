package database

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/lib/pq" // Драйвер PostgreSQL
)

// DB - глобальное подключение к базе данных
var DB *sql.DB

// Init инициализирует подключение к базе данных из переменных окружения
func init() {
	var err error

	// Формируем строку подключения из переменных окружения
	connStr := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_PORT", "5432"),
		getEnv("DB_USER", "postgres"),
		getEnv("DB_PASSWORD", "postgres"),
		getEnv("DB_NAME", "ad_market"),
		getEnv("DB_SSLMODE", "disable"),
	)

	log.Printf("🔍 Попытка подключения к БД: host=%s port=%s user=%s dbname=%s",
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_PORT", "5432"),
		getEnv("DB_USER", "postgres"),
		getEnv("DB_NAME", "ad_market"))

	DB, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("❌ Ошибка подключения к БД: %v", err)
	}

	log.Println("✅ Подключение к PostgreSQL установлено")
}

// Ping проверяет подключение к базе данных
func Ping() error {
	if DB == nil {
		return fmt.Errorf("база данных не инициализирована")
	}
	return DB.Ping()
}

// Close закрывает подключение к базе данных
func Close() error {
	if DB == nil {
		return nil
	}
	return DB.Close()
}

// getEnv получает значение переменной окружения или возвращает значение по умолчанию
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
