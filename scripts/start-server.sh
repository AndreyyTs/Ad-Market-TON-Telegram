#!/bin/bash

# Скрипт запуска сервера с загрузкой переменных окружения из .env

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_DIR"

# Загружаем переменные окружения из .env
if [ -f .env ]; then
    echo "📋 Загрузка переменных окружения из .env..."
    export $(cat .env | grep -v '^#' | xargs)
else
    echo "⚠️  Файл .env не найден, используем переменные окружения системы"
fi

# Запускаем сервер
echo "🚀 Запуск сервера..."
go run ./cmd/server/main.go
