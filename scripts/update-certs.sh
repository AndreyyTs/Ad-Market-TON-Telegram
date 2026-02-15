#!/bin/bash

# Скрипт для обновления сертификатов из Let's Encrypt в папку проекта

echo "🔄 Обновление SSL сертификатов..."

CERT_DIR="/etc/letsencrypt/live/adton.ru"

if [ ! -d "$CERT_DIR" ]; then
    echo "❌ Сертификаты не найдены в $CERT_DIR"
    echo "💡 Запустите сначала: ./scripts/setup-ssl.sh"
    exit 1
fi

# Обновляем сертификаты через certbot
echo "📜 Обновление сертификатов через certbot..."
sudo certbot renew --quiet

# Копируем обновленные сертификаты в папку проекта
echo "📦 Копирование сертификатов в папку проекта..."
mkdir -p certs
sudo cp "$CERT_DIR/fullchain.pem" certs/fullchain.pem
sudo cp "$CERT_DIR/privkey.pem" certs/privkey.pem
sudo chown $USER:$USER certs/*.pem
chmod 600 certs/privkey.pem
chmod 644 certs/fullchain.pem

echo "✅ Сертификаты обновлены в папке certs/"

# Перезапускаем сервис если он запущен
if systemctl is-active --quiet ad-market; then
    echo "🔄 Перезапуск сервиса ad-market..."
    sudo systemctl restart ad-market
    echo "✅ Сервис перезапущен"
fi
