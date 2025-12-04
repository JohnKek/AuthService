package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/lib/pq" // PostgreSQL драйвер
)

// Config хранит параметры подключения к БД
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
}

// Connect создает подключение к PostgreSQL и возвращает *sql.DB
func Connect(config *Config) (*sql.DB, error) {
	// Формируем строку подключения
	connStr := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		config.Host, config.Port, config.User, config.Password, config.DBName,
	)

	// Открываем подключение к базе данных
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("ошибка открытия подключения к БД: %w", err)
	}

	// Проверяем подключение с таймаутом
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ошибка подключения к БД: %w", err)
	}

	// Настраиваем пул подключений
	db.SetMaxOpenConns(25)                 // Максимум открытых подключений
	db.SetMaxIdleConns(5)                  // Максимум простаивающих подключений
	db.SetConnMaxLifetime(5 * time.Minute) // Время жизни подключения

	log.Println("✅ Успешное подключение к PostgreSQL")
	return db, nil
}
