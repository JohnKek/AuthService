# 🐳 Руководство по Docker и PostgreSQL

## 📚 Содержание

1. [Быстрый старт](#быстрый-старт)
2. [Что включено](#что-включено)
3. [Архитектура](#архитектура)
4. [Работа с Docker](#работа-с-docker)
5. [Работа с PostgreSQL](#работа-с-postgresql)
6. [Миграции базы данных](#миграции-базы-данных)
7. [Переменные окружения](#переменные-окружения)
8. [Отладка](#отладка)
9. [Production deployment](#production-deployment)

---

## 🚀 Быстрый старт

### Шаг 1: Запустить все сервисы

```bash
# Запуск PostgreSQL, gRPC сервера и pgAdmin
make docker-up
```

Это запустит:
- **PostgreSQL** на порту `5432`
- **gRPC сервер** на порту `50051`
- **pgAdmin** (веб-интерфейс для БД) на порту `5050`

### Шаг 2: Проверить статус

```bash
# Посмотреть запущенные контейнеры
make docker-ps

# Посмотреть логи
make docker-logs
```

### Шаг 3: Протестировать клиентом

```bash
# В другом терминале запустите клиент
cd client && go run main.go
```

### Шаг 4: Остановить все

```bash
make docker-down
```

---

## 📦 Что включено

### Сервисы в Docker Compose

1. **postgres** - PostgreSQL 16 база данных
   - Порт: 5432
   - База данных: `authdb`
   - Пользователь: `authuser`
   - Пароль: `authpassword`

2. **auth-server** - gRPC сервер авторизации
   - Порт: 50051
   - Автоматически подключается к PostgreSQL
   - Использует миграции при первом запуске

3. **pgAdmin** - Веб-интерфейс для управления БД
   - URL: http://localhost:5050
   - Email: `admin@admin.com`
   - Пароль: `admin`

---

## 🏗️ Архитектура

```
┌─────────────────────────────────────────────────────────┐
│                     Docker Network                      │
│                                                         │
│  ┌─────────────┐     ┌──────────────┐     ┌─────────┐ │
│  │   Client    │────▶│  Auth Server │────▶│ Postgres│ │
│  │  (Go App)   │     │   (gRPC)     │     │   DB    │ │
│  └─────────────┘     └──────────────┘     └─────────┘ │
│        │                    │                    │     │
│        │                    │                    │     │
│     Port:                Port:              Port:      │
│     Local              50051                5432       │
│                                                         │
│                      ┌─────────┐                       │
│                      │ pgAdmin │                       │
│                      │  (Web)  │                       │
│                      └─────────┘                       │
│                           │                            │
│                        Port:                           │
│                        5050                            │
└─────────────────────────────────────────────────────────┘
```

---

## 🐳 Работа с Docker

### Основные команды

```bash
# Запустить все сервисы
make docker-up

# Остановить все сервисы
make docker-down

# Пересобрать и перезапустить
make docker-rebuild

# Полная очистка (включая volumes с данными БД)
make docker-clean
```

### Просмотр логов

```bash
# Логи всех сервисов
make docker-logs

# Только логи gRPC сервера
make docker-logs-server

# Только логи PostgreSQL
make docker-logs-db
```

### Подключение к контейнерам

```bash
# Shell в контейнере сервера
make docker-shell-server

# psql в PostgreSQL
make docker-shell-db
```

---

## 🐘 Работа с PostgreSQL

### Подключение к базе данных

#### Через psql (из Docker)

```bash
make docker-shell-db
```

Вы окажетесь в psql оболочке:
```sql
-- Посмотреть все таблицы
\dt

-- Посмотреть пользователей
SELECT * FROM users;

-- Посмотреть refresh токены
SELECT * FROM refresh_tokens;

-- Посмотреть структуру таблицы
\d users
```

#### Через pgAdmin (веб-интерфейс)

1. Откройте http://localhost:5050
2. Войдите: `admin@admin.com` / `admin`
3. Добавьте новый сервер:
   - **Name**: Auth DB
   - **Host**: postgres (имя контейнера)
   - **Port**: 5432
   - **Database**: authdb
   - **Username**: authuser
   - **Password**: authpassword

#### Через локальный psql

```bash
psql -h localhost -p 5432 -U authuser -d authdb
# Пароль: authpassword
```

#### Через Go приложение

```go
connStr := "host=localhost port=5432 user=authuser password=authpassword dbname=authdb sslmode=disable"
db, err := sql.Open("postgres", connStr)
```

---

## 📝 Миграции базы данных

### Как работают миграции

При первом запуске PostgreSQL автоматически выполняет SQL файлы из папки `migrations/`.

### Структура миграций

```
migrations/
└── 001_init.sql    # Создает таблицы users и refresh_tokens
```

### Что создает миграция

1. **Таблица users**
   ```sql
   CREATE TABLE users (
       id SERIAL PRIMARY KEY,
       username VARCHAR(50) UNIQUE NOT NULL,
       email VARCHAR(100) UNIQUE NOT NULL,
       password_hash VARCHAR(255) NOT NULL,
       created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
       updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
   );
   ```

2. **Таблица refresh_tokens**
   ```sql
   CREATE TABLE refresh_tokens (
       id SERIAL PRIMARY KEY,
       token VARCHAR(255) UNIQUE NOT NULL,
       user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
       expires_at TIMESTAMP NOT NULL,
       created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
       last_used_at TIMESTAMP,
       revoked BOOLEAN DEFAULT FALSE,
       revoked_at TIMESTAMP
   );
   ```

3. **Индексы** для оптимизации запросов
4. **Триггеры** для автоматического обновления `updated_at`
5. **Функции** для очистки истекших токенов

### Добавление новых миграций

Создайте файл `migrations/002_your_migration.sql`:

```sql
-- Пример: добавление нового поля
ALTER TABLE users ADD COLUMN phone VARCHAR(20);

-- Создание индекса
CREATE INDEX idx_users_phone ON users(phone);
```

Затем пересоздайте контейнеры:

```bash
make docker-clean
make docker-up
```

---

## ⚙️ Переменные окружения

### Для Docker Compose

Редактируйте `docker-compose.yml`:

```yaml
environment:
  DB_HOST: postgres
  DB_PORT: 5432
  DB_USER: authuser
  DB_PASSWORD: authpassword
  DB_NAME: authdb
  JWT_SECRET: your-super-secret-jwt-key
  ACCESS_TOKEN_EXPIRY: 15m
  REFRESH_TOKEN_EXPIRY: 168h
```

### Для локальной разработки

Создайте `.env` файл из шаблона:

```bash
cp .env.example .env
```

Отредактируйте `.env`:

```bash
DB_HOST=localhost
DB_PORT=5432
DB_USER=authuser
DB_PASSWORD=authpassword
DB_NAME=authdb
JWT_SECRET=my-super-secret-key
ACCESS_TOKEN_EXPIRY=15m
REFRESH_TOKEN_EXPIRY=168h
SERVER_PORT=50051
```

Затем запустите сервер локально:

```bash
# Экспортируйте переменные
export $(cat .env | xargs)

# Запустите сервер
cd server && go run main.go
```

---

## 🔍 Отладка

### Проблема: Контейнер не запускается

```bash
# Посмотрите логи
make docker-logs

# Проверьте статус
make docker-ps

# Проверьте конфигурацию
docker-compose config
```

### Проблема: Не могу подключиться к PostgreSQL

```bash
# Проверьте, запущен ли PostgreSQL
docker-compose ps postgres

# Проверьте логи PostgreSQL
make docker-logs-db

# Проверьте здоровье контейнера
docker-compose ps
```

### Проблема: Сервер не может подключиться к БД

```bash
# Проверьте переменные окружения
docker-compose exec auth-server env | grep DB_

# Проверьте логи сервера
make docker-logs-server

# Проверьте сетевое подключение
docker-compose exec auth-server ping postgres
```

### Проблема: Миграции не применились

```bash
# Проверьте таблицы в БД
make docker-shell-db
# Затем в psql:
\dt

# Если таблиц нет, пересоздайте БД:
make docker-clean
make docker-up
```

### Полезные SQL запросы для отладки

```sql
-- Посмотреть всех пользователей
SELECT id, username, email, created_at FROM users;

-- Посмотреть все токены
SELECT
    rt.id,
    rt.token,
    u.username,
    rt.expires_at,
    rt.revoked
FROM refresh_tokens rt
JOIN users u ON rt.user_id = u.id;

-- Посмотреть истекшие токены
SELECT * FROM refresh_tokens
WHERE expires_at < NOW();

-- Очистить истекшие токены
SELECT cleanup_expired_tokens();

-- Отозвать все токены пользователя
UPDATE refresh_tokens
SET revoked = TRUE, revoked_at = NOW()
WHERE user_id = 1;
```

---

## 🚀 Production Deployment

### Важные изменения для production

1. **Измените пароли и секреты!**
   ```yaml
   JWT_SECRET: <используйте сгенерированный случайный ключ>
   POSTGRES_PASSWORD: <сильный пароль>
   ```

2. **Включите TLS для gRPC**
   ```go
   creds, _ := credentials.NewServerTLSFromFile("server.crt", "server.key")
   grpcServer := grpc.NewServer(grpc.Creds(creds))
   ```

3. **Включите SSL для PostgreSQL**
   ```yaml
   # docker-compose.yml
   command: postgres -c ssl=on -c ssl_cert_file=/path/to/cert.pem
   ```

4. **Используйте managed PostgreSQL**
   - AWS RDS
   - Google Cloud SQL
   - Azure Database for PostgreSQL
   - DigitalOcean Managed Databases

5. **Настройте backups**
   ```bash
   # Ежедневный backup
   docker-compose exec postgres pg_dump -U authuser authdb > backup.sql
   ```

6. **Мониторинг и логи**
   - Используйте Prometheus + Grafana
   - Настройте централизованное логирование (ELK stack)
   - Добавьте health checks

7. **Используйте secrets management**
   - Docker Secrets
   - Kubernetes Secrets
   - HashiCorp Vault
   - AWS Secrets Manager

### Пример production docker-compose.yml

```yaml
version: '3.8'

services:
  auth-server:
    image: your-registry.com/auth-server:v1.0.0
    restart: always
    environment:
      DB_HOST: your-production-db.amazonaws.com
      DB_PORT: 5432
      DB_USER: ${DB_USER}  # Из secrets
      DB_PASSWORD: ${DB_PASSWORD}  # Из secrets
      JWT_SECRET: ${JWT_SECRET}  # Из secrets
    deploy:
      replicas: 3
      resources:
        limits:
          cpus: '0.5'
          memory: 512M
    healthcheck:
      test: ["CMD", "grpc-health-probe", "-addr=:50051"]
      interval: 30s
      timeout: 10s
      retries: 3
```

---

## 📊 Мониторинг

### Prometheus метрики

Добавьте в `server/main.go`:

```go
import "github.com/prometheus/client_golang/prometheus"

var (
    requestsTotal = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "auth_requests_total",
            Help: "Total number of auth requests",
        },
        []string{"method", "status"},
    )
)
```

### Health Check

```bash
# Проверка здоровья контейнера
docker-compose ps

# Проверка подключения к gRPC
grpcurl -plaintext localhost:50051 list
```

---

## 🎓 Дополнительные ресурсы

- [Docker Documentation](https://docs.docker.com/)
- [PostgreSQL Documentation](https://www.postgresql.org/docs/)
- [gRPC Best Practices](https://grpc.io/docs/guides/performance/)
- [Go PostgreSQL Tutorial](https://golang.org/doc/database/querying)

---

## 💡 Советы и трюки

1. **Используйте volumes для персистентности данных**
   - Данные PostgreSQL сохраняются в Docker volume
   - Даже после `docker-compose down` данные остаются

2. **Быстрая перезагрузка сервера без пересборки**
   ```bash
   docker-compose restart auth-server
   ```

3. **Посмотреть используемое место**
   ```bash
   docker system df
   ```

4. **Очистка неиспользуемых ресурсов**
   ```bash
   docker system prune -a --volumes
   ```

5. **Экспорт и импорт данных**
   ```bash
   # Экспорт
   docker-compose exec postgres pg_dump -U authuser authdb > backup.sql

   # Импорт
   cat backup.sql | docker-compose exec -T postgres psql -U authuser authdb
   ```

---

Готово! Теперь у вас есть полноценная production-ready система авторизации с PostgreSQL! 🎉
