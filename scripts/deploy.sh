#!/bin/bash

# Скрипт для деплоя на VPS (только Go, без Nginx)

echo "🚀 Начало деплоя TON Connect dApp..."

# Проверка Go
if ! command -v go &> /dev/null; then
    echo "❌ Go не установлен. Установите Go 1.21+"
    exit 1
fi

# Проверка SSL сертификатов
# Сначала проверяем папку проекта, потом стандартное место
if [ -f "certs/fullchain.pem" ] && [ -f "certs/privkey.pem" ]; then
    CERT_PATH="certs/fullchain.pem"
    KEY_PATH="certs/privkey.pem"
    echo "✅ Используются сертификаты из папки проекта"
elif [ -f "/etc/letsencrypt/live/adton.ru/fullchain.pem" ] && [ -f "/etc/letsencrypt/live/adton.ru/privkey.pem" ]; then
    CERT_PATH="/etc/letsencrypt/live/adton.ru/fullchain.pem"
    KEY_PATH="/etc/letsencrypt/live/adton.ru/privkey.pem"
    echo "✅ Используются сертификаты из стандартного места"
else
    echo "⚠️  SSL сертификаты не найдены!"
    echo "📋 Запустите сначала: ./scripts/setup-ssl.sh"
    exit 1
fi

# Сборка приложения
echo "📦 Сборка Go приложения..."
go build -o ad_market ./cmd/server/main.go

# Настройка capabilities для порта 443
echo "🔧 Настройка capabilities для порта 443..."
sudo setcap 'cap_net_bind_service=+ep' ./ad_market

# Проверка наличия .env файла
if [ ! -f ".env" ]; then
    echo "⚠️  Файл .env не найден!"
    echo "📋 Создайте файл .env с необходимыми переменными окружения"
    exit 1
fi

# Создание systemd service
echo "⚙️  Создание systemd service..."
sudo tee /etc/systemd/system/ad-market.service > /dev/null <<EOF
[Unit]
Description=TON Connect dApp
After=network.target

[Service]
Type=simple
User=$USER
WorkingDirectory=$(pwd)
ExecStart=$(pwd)/ad_market
Restart=always
RestartSec=5
EnvironmentFile=$(pwd)/.env
Environment="PORT=443"
Environment="SSL_CERT=$CERT_PATH"
Environment="SSL_KEY=$KEY_PATH"
# Переменные из .env будут загружены автоматически через EnvironmentFile
# Если нужно переопределить PORT, SSL_CERT или SSL_KEY, используйте Environment=
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
EOF

# Перезагрузка systemd и запуск сервиса
echo "🔄 Запуск сервиса..."
sudo systemctl daemon-reload
sudo systemctl enable ad-market.service
sudo systemctl restart ad-market.service

echo "✅ Приложение запущено на HTTPS порту 443!"
echo "📋 Проверка статуса: sudo systemctl status ad-market"
echo "📋 Логи: sudo journalctl -u ad-market -f"
echo "🌐 Откройте: https://adton.ru"
