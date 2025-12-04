# Multi-stage build для оптимизации размера образа

# ========================================
# Стадия 1: Сборка приложения
# ========================================
FROM golang:1.25-alpine AS builder

# Устанавливаем рабочую директорию
WORKDIR /build

# Копируем go.mod и go.sum для кеширования зависимостей
COPY go.mod go.sum ./

# Загружаем зависимости (будет закешировано если go.mod не изменился)
RUN go mod download

# Копируем исходный код
COPY . .

# Компилируем сервер
# -ldflags="-w -s" уменьшает размер бинарника (убирает debug info)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o auth-server ./server/main.go

# ========================================
# Стадия 2: Финальный образ
# ========================================
FROM alpine:latest

# Устанавливаем ca-certificates для HTTPS запросов
RUN apk --no-cache add ca-certificates tzdata

# Создаем непривилегированного пользователя
RUN addgroup -g 1000 appuser && \
    adduser -D -u 1000 -G appuser appuser

# Устанавливаем рабочую директорию
WORKDIR /app

# Копируем скомпилированный бинарник из стадии сборки
COPY --from=builder /build/auth-server .

# Меняем владельца файлов
RUN chown -R appuser:appuser /app

# Переключаемся на непривилегированного пользователя
USER appuser

# Открываем порт gRPC сервера
EXPOSE 50051

# Запускаем сервер
CMD ["./auth-server"]
