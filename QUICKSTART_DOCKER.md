# ⚡ Быстрый старт с Docker и PostgreSQL

## 🎯 Для нетерпеливых

Хотите **сразу** запустить весь проект с PostgreSQL? Вот три команды:

```bash
# 1. Запустить все сервисы (PostgreSQL + gRPC сервер)
make docker-up

# 2. В другом терминале - запустить клиент для тестирования
cd client && go run main.go

# 3. Остановить все
make docker-down
```

**Готово!** 🎉

---

## 📋 Что это запустит?

После `make docker-up` у вас будет:

- ✅ **PostgreSQL** база данных на `localhost:5432`
- ✅ **gRPC сервер** на `localhost:50051`
- ✅ **pgAdmin** (веб-интерфейс для БД) на `http://localhost:5050`
- ✅ **Автоматические миграции** (таблицы users и refresh_tokens)

---

## 🧪 Тестирование

После запуска `make docker-up`, откройте новый терминал и запустите клиент:

```bash
cd client && go run main.go
```

Вы увидите:

```
=== Демонстрация Access и Refresh токенов ===

📝 Шаг 1: Регистрация нового пользователя
✅ Регистрация успешна!
   User ID: 1
   Username: maria_ivanova
   ...

🔐 Шаг 2: Проверка валидности access токена
✅ Access токен валиден!
   ...

🔒 Шаг 2.1: Защищенный запрос - получение профиля
✅ Профиль успешно получен!
   ...
```

---

## 🔍 Просмотр данных в PostgreSQL

### Вариант 1: Через psql (терминал)

```bash
make docker-shell-db
```

Затем в psql:

```sql
-- Посмотреть всех пользователей
SELECT * FROM users;

-- Посмотреть refresh токены
SELECT * FROM refresh_tokens;

-- Выйти из psql
\q
```

### Вариант 2: Через pgAdmin (веб-интерфейс)

1. Откройте: http://localhost:5050
2. Войдите:
   - Email: `admin@admin.com`
   - Пароль: `admin`
3. Добавьте сервер:
   - Host: `postgres`
   - Port: `5432`
   - Database: `authdb`
   - Username: `authuser`
   - Password: `authpassword`

---

## 🛠️ Полезные команды

```bash
# Посмотреть логи всех сервисов
make docker-logs

# Посмотреть только логи gRPC сервера
make docker-logs-server

# Посмотреть статус контейнеров
make docker-ps

# Пересобрать все контейнеры (если изменили код)
make docker-rebuild

# Полная очистка (удалит все данные!)
make docker-clean
```

---

## 🎓 Что происходит под капотом?

### 1. `make docker-up` запускает:

**PostgreSQL контейнер:**
- Создает базу данных `authdb`
- Применяет миграции из `migrations/001_init.sql`
- Создает таблицы `users` и `refresh_tokens`

**gRPC сервер контейнер:**
- Собирает Go приложение
- Подключается к PostgreSQL
- Запускает gRPC сервер на порту 50051

**pgAdmin контейнер:**
- Запускает веб-интерфейс для управления БД

### 2. Клиент тестирует:

- Регистрацию пользователя (INSERT в users)
- Создание access и refresh токенов
- Валидацию токенов
- Защищенные запросы (требуют токен)
- Обновление токенов (refresh token rotation)

### 3. Данные хранятся:

- Пользователи → `users` таблица в PostgreSQL
- Refresh токены → `refresh_tokens` таблица в PostgreSQL
- Access токены → только в памяти (JWT)

---

## 🚨 Решение проблем

### Порты заняты

```bash
# Проверить, что занимает порт 5432
lsof -i :5432

# Остановить конфликтующие сервисы
brew services stop postgresql
```

### Контейнеры не запускаются

```bash
# Посмотреть логи
make docker-logs

# Полная перезагрузка
make docker-clean
make docker-up
```

### База данных пуста

```bash
# Проверить миграции
make docker-shell-db
\dt  # Должны быть таблицы users и refresh_tokens

# Если таблиц нет - пересоздать БД
make docker-clean
make docker-up
```

---

## 📚 Дальнейшее чтение

- **Подробная документация**: [DOCKER_GUIDE.md](./DOCKER_GUIDE.md)
- **Как работает авторизация**: [HOW_AUTH_WORKS.md](./HOW_AUTH_WORKS.md)
- **Access и Refresh токены**: [ACCESS_REFRESH_TOKENS.md](./ACCESS_REFRESH_TOKENS.md)
- **Безопасность JWT**: [JWT_SECURITY.md](./JWT_SECURITY.md)

---

## 💡 Следующие шаги

1. **Изучите код:**
   - `server/main.go` - gRPC сервер с PostgreSQL
   - `migrations/001_init.sql` - SQL миграции
   - `docker-compose.yml` - конфигурация Docker

2. **Поэкспериментируйте:**
   ```bash
   # Измените время жизни токенов в docker-compose.yml
   ACCESS_TOKEN_EXPIRY: 5m  # Вместо 15m

   # Перезапустите
   make docker-rebuild
   ```

3. **Добавьте свои фичи:**
   - Создайте новую миграцию в `migrations/`
   - Добавьте новый метод в proto
   - Реализуйте новый endpoint в server/main.go

---

Вот и всё! Теперь у вас есть production-ready система авторизации с PostgreSQL! 🚀

Если что-то непонятно - смотрите [DOCKER_GUIDE.md](./DOCKER_GUIDE.md) для подробных инструкций.
