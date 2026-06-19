package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"golang.org/x/crypto/bcrypt"

	"qpl/internal/store"
	"qpl/internal/web"
)

//go:embed templates/*.html
var templatesDir embed.FS

//go:embed static
var staticDir embed.FS

func main() {
	dbPath := getenv("QPL_DB", "qpl.db")
	addr := ":" + getenv("PORT", "8080")

	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("не удалось открыть базу данных: %v", err)
	}
	defer st.Close()

	if !st.IsSeeded() {
		log.Println("база пуста — наполняю демо-данными...")
		if err := st.Seed(mustHash("admin123"), mustHash("fan123")); err != nil {
			log.Fatalf("ошибка наполнения базы: %v", err)
		}
		log.Println("готово: 14 клубов, составы, календарь, новости, билеты")
	}

	templatesFS, err := fs.Sub(templatesDir, "templates")
	if err != nil {
		log.Fatal(err)
	}
	staticFS, err := fs.Sub(staticDir, "static")
	if err != nil {
		log.Fatal(err)
	}

	srv, err := web.New(st, templatesFS, staticFS, "uploads")
	if err != nil {
		log.Fatalf("ошибка инициализации сервера: %v", err)
	}

	log.Printf("Qazaqstan Premier League — сервер запущен на http://localhost%s", addr)
	log.Printf("Админ: admin@qpl.kz / admin123   ·   Болельщик: fan@qpl.kz / fan123")
	if os.Getenv("GEMINI_API_KEY") != "" {
		log.Printf("Помощник «Дос»: режим нейросети (Google Gemini) включён")
	} else {
		log.Printf("Помощник «Дос»: офлайн-режим (умные ответы из БД). Для режима нейросети задайте GEMINI_API_KEY")
	}
	if err := http.ListenAndServe(addr, srv.Routes()); err != nil {
		log.Fatal(err)
	}
}

func mustHash(pw string) string {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	return string(h)
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
