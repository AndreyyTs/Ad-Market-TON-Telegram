#!/bin/bash

# Скрипт для управления PostgreSQL в Docker

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_DIR"

# Проверка прав доступа к Docker
if ! docker info &> /dev/null; then
    echo "⚠️  Нет доступа к Docker daemon"
    echo ""
    echo "Попробуйте один из вариантов:"
    echo "  1. Выйдите и войдите снова (чтобы изменения группы вступили в силу)"
    echo "  2. Или выполните: newgrp docker"
    echo "  3. Или используйте sudo: sudo $0 $@"
    echo ""
    exit 1
fi

# Определение команды docker compose (поддержка v1 и v2)
if command -v docker &> /dev/null && docker compose version &> /dev/null; then
    DOCKER_COMPOSE="docker compose"
elif command -v docker-compose &> /dev/null; then
    DOCKER_COMPOSE="docker-compose"
else
    echo "❌ Docker Compose не найден!"
    echo "   Установите Docker: sudo ./scripts/install-docker.sh"
    exit 1
fi

case "$1" in
    start)
        echo "🚀 Запуск PostgreSQL в Docker..."
        $DOCKER_COMPOSE up -d postgres
        echo "⏳ Ожидание готовности БД..."
        sleep 5
        echo "✅ PostgreSQL запущен на порту 6666"
        echo "📋 Подключение:"
        echo "   Host: localhost"
        echo "   Port: 6666"
        echo "   Database: ad_market"
        echo "   User: ad_market_user"
        echo "   Password: см. .env файл или docker-compose.yml"
        ;;
    stop)
        echo "🛑 Остановка PostgreSQL..."
        $DOCKER_COMPOSE stop postgres
        echo "✅ PostgreSQL остановлен"
        ;;
    restart)
        echo "🔄 Перезапуск PostgreSQL..."
        $DOCKER_COMPOSE restart postgres
        echo "✅ PostgreSQL перезапущен"
        ;;
    logs)
        $DOCKER_COMPOSE logs -f postgres
        ;;
    status)
        $DOCKER_COMPOSE ps postgres
        ;;
    shell)
        echo "🔧 Подключение к PostgreSQL через psql..."
        $DOCKER_COMPOSE exec postgres psql -U ad_market_user -d ad_market
        ;;
    backup)
        BACKUP_FILE="backup_$(date +%Y%m%d_%H%M%S).sql"
        echo "💾 Создание бэкапа в $BACKUP_FILE..."
        $DOCKER_COMPOSE exec -T postgres pg_dump -U ad_market_user ad_market > "$BACKUP_FILE"
        echo "✅ Бэкап создан: $BACKUP_FILE"
        ;;
    restore)
        if [ -z "$2" ]; then
            echo "❌ Укажите файл бэкапа: $0 restore backup.sql"
            exit 1
        fi
        echo "📥 Восстановление из $2..."
        $DOCKER_COMPOSE exec -T postgres psql -U ad_market_user -d ad_market < "$2"
        echo "✅ База данных восстановлена"
        ;;
    remove)
        echo "⚠️  ВНИМАНИЕ: Это удалит все данные БД!"
        read -p "Продолжить? (yes/no): " confirm
        if [ "$confirm" = "yes" ]; then
            $DOCKER_COMPOSE down -v
            echo "✅ Контейнер и данные удалены"
        else
            echo "❌ Отменено"
        fi
        ;;
    *)
        echo "Использование: $0 {start|stop|restart|logs|status|shell|backup|restore|remove}"
        echo ""
        echo "Команды:"
        echo "  start    - Запустить PostgreSQL"
        echo "  stop     - Остановить PostgreSQL"
        echo "  restart  - Перезапустить PostgreSQL"
        echo "  logs     - Показать логи"
        echo "  status   - Показать статус"
        echo "  shell    - Открыть psql shell"
        echo "  backup   - Создать бэкап БД"
        echo "  restore  - Восстановить БД из бэкапа"
        echo "  remove   - Удалить контейнер и данные"
        exit 1
        ;;
esac
