-- Миграция 001: Инициализация базы данных
-- Создание таблиц для хранения пользователей и токенов

-- =====================================================
-- Таблица пользователей
-- =====================================================
CREATE TABLE IF NOT EXISTS users (
    id SERIAL PRIMARY KEY,
    username VARCHAR(50) UNIQUE NOT NULL,
    email VARCHAR(100) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,  -- bcrypt хеш пароля
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Индексы для быстрого поиска пользователей
CREATE INDEX idx_users_username ON users(username);
CREATE INDEX idx_users_email ON users(email);

-- Комментарии для документации
COMMENT ON TABLE users IS 'Таблица пользователей системы';
COMMENT ON COLUMN users.id IS 'Уникальный ID пользователя';
COMMENT ON COLUMN users.username IS 'Уникальное имя пользователя';
COMMENT ON COLUMN users.email IS 'Уникальный email пользователя';
COMMENT ON COLUMN users.password_hash IS 'Bcrypt хеш пароля (с солью)';
COMMENT ON COLUMN users.created_at IS 'Время регистрации пользователя';
COMMENT ON COLUMN users.updated_at IS 'Время последнего обновления профиля';

-- =====================================================
-- Таблица refresh токенов
-- =====================================================
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id SERIAL PRIMARY KEY,
    token VARCHAR(255) UNIQUE NOT NULL,  -- Сам refresh токен
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMP NOT NULL,       -- Время истечения токена
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_used_at TIMESTAMP,              -- Время последнего использования
    revoked BOOLEAN DEFAULT FALSE,       -- Отозван ли токен
    revoked_at TIMESTAMP                 -- Время отзыва
);

-- Индексы для оптимизации запросов
CREATE INDEX idx_refresh_tokens_token ON refresh_tokens(token);
CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_tokens_expires_at ON refresh_tokens(expires_at);

-- Комментарии
COMMENT ON TABLE refresh_tokens IS 'Таблица refresh токенов для продления сессий';
COMMENT ON COLUMN refresh_tokens.token IS 'Уникальный refresh токен (hex строка)';
COMMENT ON COLUMN refresh_tokens.user_id IS 'ID пользователя, которому принадлежит токен';
COMMENT ON COLUMN refresh_tokens.expires_at IS 'Время истечения токена (обычно 7 дней)';
COMMENT ON COLUMN refresh_tokens.created_at IS 'Время создания токена';
COMMENT ON COLUMN refresh_tokens.last_used_at IS 'Время последнего использования токена';
COMMENT ON COLUMN refresh_tokens.revoked IS 'Флаг отзыва токена (для мгновенного завершения сессии)';
COMMENT ON COLUMN refresh_tokens.revoked_at IS 'Время отзыва токена';

-- =====================================================
-- Функция для автоматического обновления updated_at
-- =====================================================
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Триггер для автоматического обновления updated_at при изменении пользователя
CREATE TRIGGER update_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- =====================================================
-- Функция для очистки истекших токенов (housekeeping)
-- =====================================================
CREATE OR REPLACE FUNCTION cleanup_expired_tokens()
RETURNS INTEGER AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    DELETE FROM refresh_tokens
    WHERE expires_at < CURRENT_TIMESTAMP
       OR revoked = TRUE;

    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$$ LANGUAGE plpgsql;

-- Комментарий на функцию
COMMENT ON FUNCTION cleanup_expired_tokens() IS 'Удаляет истекшие и отозванные токены из БД';

-- =====================================================
-- Тестовые данные (опционально, для разработки)
-- =====================================================
-- Раскомментируйте, если хотите создать тестового пользователя
-- Пароль: "password123" (bcrypt хеш)
/*
INSERT INTO users (username, email, password_hash)
VALUES (
    'testuser',
    'test@example.com',
    '$2a$10$N9qo8uLOickgx2ZMRZoMye7FRNbZj3YVa4qHzYVhRiFVkHJTdBqIS'
) ON CONFLICT DO NOTHING;
*/

-- Вывод информации об успешной миграции
DO $$
BEGIN
    RAISE NOTICE 'Миграция 001_init.sql успешно выполнена!';
    RAISE NOTICE 'Созданы таблицы: users, refresh_tokens';
    RAISE NOTICE 'Добавлены индексы для оптимизации';
    RAISE NOTICE 'Добавлена функция очистки истекших токенов';
END $$;
