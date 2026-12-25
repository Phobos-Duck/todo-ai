// Package main запускает серверную часть веб-приложения TODO AI.
//
// Пакет отвечает за инициализацию базы данных SQLite,
// настройку HTTP-сервера и запуск REST API приложения.
//
// При запуске выполняется подготовка базы данных,
// регистрация HTTP-маршрутов и запуск сервера,
// обрабатывающего запросы клиентской части React.
package main

import (
	"log"
	"net/http"
	"os"

	"example.com/todo-ai/middleware"
	"example.com/todo-ai/router"
)

// main выполняет инициализацию базы данных и запускает HTTP-сервер приложения.
func main() {
	if err := middleware.InitDB(); err != nil {
		log.Fatalf("database initialization failed: %v", err)
	}
	defer middleware.CloseDB()

	addr := os.Getenv("APP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	handler := router.Router()
	log.Printf("TaskFlow AI server is listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, handler))
}
