#!/bin/bash

# Скрипт для проверки DNS и доступности домена

echo "🔍 Проверка DNS и доступности adton.ru"
echo ""

# Определяем IP сервера
SERVER_IP=$(curl -s ifconfig.me 2>/dev/null || curl -s ipinfo.io/ip 2>/dev/null || echo "")
echo "🌐 IP адрес сервера: $SERVER_IP"

# Проверяем DNS
echo ""
echo "📋 Проверка DNS записи..."
DNS_IP=$(dig +short adton.ru A 2>/dev/null | head -1 || echo "")

if [ -z "$DNS_IP" ]; then
    echo "❌ DNS запись для adton.ru не найдена!"
    echo ""
    echo "💡 Настройте DNS запись:"
    echo "   Тип: A"
    echo "   Имя: adton.ru (или @)"
    echo "   Значение: $SERVER_IP"
    echo ""
    echo "📖 Подробная инструкция: docs/DNS_SETUP.md"
    exit 1
fi

echo "✅ DNS запись найдена: adton.ru -> $DNS_IP"

if [ "$DNS_IP" != "$SERVER_IP" ]; then
    echo "⚠️  ВНИМАНИЕ: DNS указывает на другой IP!"
    echo "   Ожидается: $SERVER_IP"
    echo "   Получено: $DNS_IP"
    exit 1
fi

echo "✅ DNS запись настроена правильно"

# Проверяем доступность порта 80 извне
echo ""
echo "🔍 Проверка доступности порта 80 из интернета..."
if curl -s --max-time 5 "http://adton.ru" > /dev/null 2>&1; then
    echo "✅ Домен доступен по HTTP (порт 80)"
else
    echo "⚠️  Домен недоступен по HTTP (порт 80)"
    echo "💡 Возможные причины:"
    echo "   - Порт 80 не открыт в файрволе"
    echo "   - На сервере не запущен HTTP сервер"
    echo "   - Правила файрвола в панели облачного провайдера"
fi

# Проверяем порт 80 локально
echo ""
echo "🔍 Проверка порта 80 локально..."
if sudo netstat -tlnp 2>/dev/null | grep -q ":80 "; then
    echo "✅ Порт 80 занят локально:"
    sudo netstat -tlnp | grep ":80 "
else
    echo "⚠️  Порт 80 свободен локально"
    echo "💡 Для получения сертификата нужно временно запустить HTTP сервер на порту 80"
fi

echo ""
echo "📋 Резюме:"
echo "   DNS: $([ -n "$DNS_IP" ] && echo "✅ Настроен" || echo "❌ Не настроен")"
echo "   IP совпадение: $([ "$DNS_IP" = "$SERVER_IP" ] && echo "✅ Да" || echo "❌ Нет")"
echo ""
echo "💡 Если все проверки пройдены, запустите: ./scripts/setup-ssl.sh"
