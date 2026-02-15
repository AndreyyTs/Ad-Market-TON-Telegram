#!/bin/bash

# Скрипт установки Docker и Docker Compose

set -e

echo "🐳 Установка Docker и Docker Compose..."

# Проверка, запущен ли скрипт от root или с sudo
if [ "$EUID" -ne 0 ]; then 
    echo "⚠️  Этот скрипт требует прав root. Используйте sudo:"
    echo "   sudo ./scripts/install-docker.sh"
    exit 1
fi

# Определение дистрибутива
if [ -f /etc/os-release ]; then
    . /etc/os-release
    OS=$ID
    VER=$VERSION_ID
else
    echo "❌ Не удалось определить операционную систему"
    exit 1
fi

echo "📋 Обнаружена ОС: $OS $VER"

# Установка Docker для Ubuntu/Debian
if [ "$OS" = "ubuntu" ] || [ "$OS" = "debian" ]; then
    echo "📦 Обновление списка пакетов..."
    apt-get update

    echo "📦 Установка зависимостей..."
    apt-get install -y \
        ca-certificates \
        curl \
        gnupg \
        lsb-release

    echo "📦 Добавление официального GPG ключа Docker..."
    install -m 0755 -d /etc/apt/keyrings
    curl -fsSL https://download.docker.com/linux/$OS/gpg | gpg --dearmor -o /etc/apt/keyrings/docker.gpg
    chmod a+r /etc/apt/keyrings/docker.gpg

    echo "📦 Добавление репозитория Docker..."
    echo \
      "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/$OS \
      $(lsb_release -cs) stable" | tee /etc/apt/sources.list.d/docker.list > /dev/null

    echo "📦 Установка Docker..."
    apt-get update
    apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

    echo "✅ Docker установлен!"
fi

# Установка Docker для других дистрибутивов (можно расширить)
if [ "$OS" = "centos" ] || [ "$OS" = "rhel" ] || [ "$OS" = "fedora" ]; then
    echo "📦 Установка Docker для $OS..."
    # Добавьте команды для CentOS/RHEL/Fedora при необходимости
    echo "⚠️  Автоматическая установка для $OS не реализована"
    echo "   Установите Docker вручную: https://docs.docker.com/engine/install/"
    exit 1
fi

# Добавление текущего пользователя в группу docker (если не root)
if [ -n "$SUDO_USER" ]; then
    echo "👤 Добавление пользователя $SUDO_USER в группу docker..."
    usermod -aG docker $SUDO_USER
    echo "✅ Пользователь добавлен в группу docker"
    echo "⚠️  Выйдите и войдите снова, чтобы изменения вступили в силу"
fi

# Запуск Docker
echo "🚀 Запуск службы Docker..."
systemctl enable docker
systemctl start docker

# Проверка установки
echo "🔍 Проверка установки..."
docker --version
docker compose version

echo ""
echo "✅ Docker и Docker Compose успешно установлены!"
echo ""
echo "📋 Следующие шаги:"
echo "   1. Если вы не root, выйдите и войдите снова"
echo "   2. Запустите PostgreSQL: ./scripts/docker-db.sh start"
echo ""
