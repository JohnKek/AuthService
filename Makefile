.PHONY: help proto deps server client test clean docker-up docker-down docker-logs docker-ps docker-rebuild

# Добавляем GOPATH/bin в PATH для всех команд
export PATH := $(shell go env GOPATH)/bin:$(PATH)

# По умолчанию показываем help
.DEFAULT_GOAL := help

## help: Показать это сообщение помощи
help:
	@echo "Доступные команды:"
	@echo ""
	@grep -E '^## ' Makefile | sed 's/## /  /' | column -t -s ':'

## proto: Генерировать Go код из .proto файлов
proto:
	@echo "📦 Генерация Go кода из proto файлов..."
	protoc --go_out=. --go_opt=paths=source_relative \
	       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
	       proto/auth.proto
	@echo "✅ Готово! Созданы файлы: proto/auth.pb.go и proto/auth_grpc.pb.go"

## deps: Установить все зависимости
deps:
	@echo "📥 Установка зависимостей..."
	go mod download
	go mod tidy
	@echo "✅ Зависимости установлены!"

## server: Запустить gRPC сервер
server:
	@echo "🚀 Запуск gRPC сервера на порту 50051..."
	cd server && go run main.go

## client: Запустить тестовый клиент
client:
	@echo "🔌 Запуск тестового клиента..."
	cd client && go run main.go

## test: Запустить все тесты
test:
	@echo "🧪 Запуск тестов..."
	go test -v ./...

## clean: Удалить сгенерированные файлы
clean:
	@echo "🧹 Очистка сгенерированных файлов..."
	rm -f proto/*.pb.go
	@echo "✅ Очистка завершена!"

## install-tools: Установить необходимые инструменты (protoc плагины)
install-tools:
	@echo "🔧 Установка инструментов..."
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	@echo "✅ Инструменты установлены!"

## build: Собрать сервер и клиент
build:
	@echo "🔨 Сборка сервера..."
	cd server && go build -o ../bin/server main.go
	@echo "🔨 Сборка клиента..."
	cd client && go build -o ../bin/client main.go
	@echo "✅ Готово! Бинарные файлы в папке bin/"

## run-all: Генерация proto, установка зависимостей и запуск
run-all: proto deps
	@echo "✅ Проект готов к работе!"
	@echo ""
	@echo "Для запуска сервера: make server"
	@echo "Для запуска клиента (в другом терминале): make client"

## ========================================
## Docker команды
## ========================================

## docker-up: Запустить все сервисы в Docker (PostgreSQL + gRPC сервер)
docker-up:
	@echo "🐳 Запуск Docker контейнеров..."
	docker-compose up -d
	@echo "✅ Контейнеры запущены!"
	@echo ""
	@echo "📊 Доступные сервисы:"
	@echo "  - gRPC сервер: localhost:50051"
	@echo "  - PostgreSQL: localhost:5432"
	@echo "  - pgAdmin: http://localhost:5050"
	@echo ""
	@echo "Для просмотра логов: make docker-logs"

## docker-down: Остановить все Docker контейнеры
docker-down:
	@echo "🛑 Остановка Docker контейнеров..."
	docker-compose down
	@echo "✅ Контейнеры остановлены!"

## docker-logs: Показать логи всех контейнеров
docker-logs:
	@echo "📋 Логи контейнеров:"
	docker-compose logs -f

## docker-logs-server: Показать логи только gRPC сервера
docker-logs-server:
	@echo "📋 Логи gRPC сервера:"
	docker-compose logs -f auth-server

## docker-logs-db: Показать логи только PostgreSQL
docker-logs-db:
	@echo "📋 Логи PostgreSQL:"
	docker-compose logs -f postgres

## docker-ps: Показать статус контейнеров
docker-ps:
	@echo "📦 Статус контейнеров:"
	docker-compose ps

## docker-rebuild: Пересобрать и перезапустить контейнеры
docker-rebuild:
	@echo "🔄 Пересборка контейнеров..."
	docker-compose down
	docker-compose build --no-cache
	docker-compose up -d
	@echo "✅ Контейнеры пересобраны и запущены!"

## docker-clean: Остановить и удалить все контейнеры и volumes
docker-clean:
	@echo "🧹 Полная очистка Docker..."
	docker-compose down -v
	@echo "✅ Очистка завершена!"

## docker-shell-db: Подключиться к PostgreSQL через psql
docker-shell-db:
	@echo "🐘 Подключение к PostgreSQL..."
	docker-compose exec postgres psql -U authuser -d authdb

## docker-shell-server: Подключиться к контейнеру сервера
docker-shell-server:
	@echo "🔧 Подключение к контейнеру сервера..."
	docker-compose exec auth-server sh
