#!/bin/bash

# Скрипт для настройки SSL через Let's Encrypt (https://letsencrypt.org/)

echo "🔒 Настройка SSL сертификата через Let's Encrypt для adton.ru"
echo ""

# Установка certbot если не установлен
if ! command -v certbot &> /dev/null; then
    echo "📦 Установка certbot..."
    sudo apt-get update
    sudo apt-get install -y certbot
fi

# Проверка DNS и IP сервера
echo "📋 Проверка DNS и сетевых настроек..."
SERVER_IP=$(curl -s ifconfig.me 2>/dev/null || curl -s ipinfo.io/ip 2>/dev/null || echo "")
DNS_IP=$(dig +short adton.ru A 2>/dev/null | head -1 || echo "")

if [ -z "$SERVER_IP" ]; then
    echo "⚠️  Не удалось определить IP сервера автоматически"
    read -p "Введите IP адрес вашего сервера: " SERVER_IP
fi

echo "🌐 IP адрес сервера: $SERVER_IP"

if [ -z "$DNS_IP" ]; then
    echo "❌ DNS запись для adton.ru не найдена или не настроена!"
    echo "💡 Настройте DNS запись:"
    echo "   Тип: A"
    echo "   Имя: adton.ru"
    echo "   Значение: $SERVER_IP"
    echo ""
    read -p "Нажмите Enter после настройки DNS и подождите несколько минут для распространения..."
    
    # Повторная проверка DNS
    echo "🔄 Повторная проверка DNS..."
    sleep 5
    DNS_IP=$(dig +short adton.ru A 2>/dev/null | head -1 || echo "")
fi

if [ "$DNS_IP" != "$SERVER_IP" ]; then
    echo "⚠️  ВНИМАНИЕ: DNS запись указывает на другой IP!"
    echo "   DNS возвращает: $DNS_IP"
    echo "   IP сервера: $SERVER_IP"
    echo ""
    echo "💡 Убедитесь, что DNS запись настроена правильно"
    read -p "Продолжить все равно? (y/N): " CONTINUE
    if [ "$CONTINUE" != "y" ] && [ "$CONTINUE" != "Y" ]; then
        echo "❌ Отменено пользователем"
        exit 1
    fi
else
    echo "✅ DNS запись настроена правильно: adton.ru -> $DNS_IP"
fi

# Проверка порта 80
echo ""
echo "🔍 Проверка порта 80..."
if sudo netstat -tlnp 2>/dev/null | grep -q ":80 "; then
    echo "⚠️  Порт 80 занят!"
    echo "   Остановите сервис, который использует порт 80:"
    sudo netstat -tlnp | grep ":80 "
    echo ""
    read -p "Нажмите Enter после освобождения порта 80..."
else
    echo "✅ Порт 80 свободен"
fi

# Проверка файрвола
echo ""
echo "🔍 Проверка файрвола..."
if command -v ufw &> /dev/null; then
    UFW_STATUS=$(sudo ufw status 2>/dev/null | head -1)
    if echo "$UFW_STATUS" | grep -q "active"; then
        echo "⚠️  UFW файрвол активен"
        if ! sudo ufw status | grep -q "80.*ALLOW"; then
            echo "💡 Открываем порт 80 для Let's Encrypt..."
            sudo ufw allow 80/tcp
        fi
        if ! sudo ufw status | grep -q "443.*ALLOW"; then
            echo "💡 Открываем порт 443 для HTTPS..."
            sudo ufw allow 443/tcp
        fi
    else
        echo "✅ UFW файрвол неактивен"
    fi
fi

# Получение сертификата в standalone режиме
echo ""
echo "📜 Получение SSL сертификата от Let's Encrypt..."
echo ""

# Запрашиваем email для уведомлений
read -p "Введите email для уведомлений о сертификате (или нажмите Enter для пропуска): " EMAIL

if [ -z "$EMAIL" ]; then
    EMAIL="admin@adton.ru"
fi

# Получаем сертификат
echo ""
echo "📜 Получение SSL сертификата от Let's Encrypt..."
echo "   Домен: adton.ru"
echo "   Email: $EMAIL"
echo ""

# Пробуем получить сертификат через HTTP challenge
echo "🔄 Попытка получения через HTTP challenge (порт 80)..."
sudo certbot certonly --standalone \
    -d adton.ru \
    --non-interactive \
    --agree-tos \
    --email "$EMAIL" \
    --preferred-challenges http \
    --verbose

CERTBOT_EXIT_CODE=$?

if [ $CERTBOT_EXIT_CODE -ne 0 ]; then
    echo ""
    echo "⚠️  HTTP challenge не удался. Пробуем альтернативные методы..."
    echo ""
    echo "💡 Возможные решения:"
    echo "   1. Убедитесь, что домен adton.ru указывает на IP: $SERVER_IP"
    echo "   2. Проверьте, что порт 80 доступен из интернета"
    echo "   3. Если используете облачный провайдер, проверьте правила файрвола в панели управления"
    echo ""
    echo "📋 Для диагностики выполните:"
    echo "   curl http://adton.ru/.well-known/acme-challenge/test"
    echo ""
    read -p "Продолжить с DNS challenge? (y/N): " USE_DNS
    if [ "$USE_DNS" = "y" ] || [ "$USE_DNS" = "Y" ]; then
        echo "🔄 Использование DNS challenge..."
        sudo certbot certonly --manual \
            -d adton.ru \
            --preferred-challenges dns \
            --agree-tos \
            --email "$EMAIL" \
            --manual-public-ip-logging-ok
        CERTBOT_EXIT_CODE=$?
    else
        echo "❌ Получение сертификата отменено"
        exit 1
    fi
fi

if [ $CERTBOT_EXIT_CODE -eq 0 ]; then
    echo ""
    echo "✅ Сертификат успешно получен!"
    
    # Настройка прав доступа
    echo ""
    echo "🔧 Настройка прав доступа к сертификатам..."
    sudo chmod 755 /etc/letsencrypt/live 2>/dev/null || true
    sudo chmod 755 /etc/letsencrypt/archive 2>/dev/null || true
    sudo chmod 755 /etc/letsencrypt 2>/dev/null || true
    
    # Настройка автообновления
    echo "🔄 Настройка автообновления сертификата..."
    sudo systemctl enable certbot.timer 2>/dev/null || true
    sudo systemctl start certbot.timer 2>/dev/null || true
    
    # Проверка сертификата
    CERT_DIR="/etc/letsencrypt/live/adton.ru"
    if [ -d "$CERT_DIR" ]; then
        echo ""
        echo "✅ Сертификаты находятся в: $CERT_DIR"
        echo ""
        # Копируем сертификаты в папку проекта
        echo "📦 Копирование сертификатов в папку проекта..."
        mkdir -p certs
        sudo cp "$CERT_DIR/fullchain.pem" certs/fullchain.pem
        sudo cp "$CERT_DIR/privkey.pem" certs/privkey.pem
        sudo chown $USER:$USER certs/*.pem
        chmod 600 certs/privkey.pem
        chmod 644 certs/fullchain.pem
        echo "✅ Сертификаты скопированы в папку certs/"
        echo ""
        echo "📋 Проверка сертификата:"
        sudo certbot certificates
        echo ""
        echo "🚀 Теперь можно запустить сервер:"
        echo "   go run ./cmd/server/main.go"
        echo ""
        echo "🌐 Сервер будет доступен по адресу: https://adton.ru"
    else
        echo "❌ Ошибка: сертификаты не найдены в $CERT_DIR"
        exit 1
    fi
else
    echo ""
    echo "❌ Ошибка при получении сертификата"
    echo "💡 Возможные причины:"
    echo "   - Домен не указывает на этот IP"
    echo "   - Порт 80 занят"
    echo "   - Файрвол блокирует порт 80"
    echo ""
    echo "📋 Проверьте:"
    echo "   - DNS запись: dig adton.ru"
    echo "   - Занятость порта: sudo netstat -tlnp | grep :80"
    exit 1
fi
