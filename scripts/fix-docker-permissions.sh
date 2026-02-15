#!/bin/bash

# Скрипт для применения изменений группы docker без перелогина

echo "🔧 Применение изменений группы docker..."

# Проверка, что пользователь в группе docker
if groups | grep -q docker; then
    echo "✅ Пользователь уже в группе docker"
    echo ""
    echo "Для применения изменений выполните:"
    echo "  newgrp docker"
    echo ""
    echo "Или выйдите и войдите снова."
else
    echo "⚠️  Пользователь не в группе docker"
    echo "Добавление в группу..."
    sudo usermod -aG docker $USER
    echo "✅ Пользователь добавлен в группу docker"
    echo ""
    echo "Для применения изменений выполните:"
    echo "  newgrp docker"
    echo ""
    echo "Или выйдите и войдите снова."
fi
