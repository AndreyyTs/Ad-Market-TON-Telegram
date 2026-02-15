package handlers

import (
	"net/http"

	"ad_market/internal/static"
)

// ServeIndex отдает главную страницу приложения (index.html)
func ServeIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(static.IndexHTML)
}

// ServeManifest отдает manifest файл для TON Connect
// КРИТИЧНО: CORS заголовки обязательны для работы TON Connect
// Используем charset=UTF-8 для правильной обработки кириллицы и совместимости с MyTonWallet
func ServeManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(static.TonconnectManifest)
}

// ServeIcon отдает иконку приложения для TON Connect
func ServeIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=31536000")
	w.Write(static.Icon)
}
