# 🚫 Мгновенное завершение сессии: Отзыв токенов

## 🎯 Проблема

**Ситуация:**
```
Администратор хочет немедленно заблокировать пользователя
НО access токен живет еще 15 минут!
```

**Почему это проблема:**

```
10:00 → Пользователь украл данные
10:01 → Администратор удалил его аккаунт
10:02 → Пользователь ВСЕ ЕЩЕ может делать запросы!
        Access токен валиден до 10:15!
10:15 → Токен наконец истекает
```

⏰ **Окно уязвимости: 15 минут**

## 📚 Почему JWT токены нельзя просто "отменить"

### Проблема stateless токенов

**Обычный подход (без JWT):**
```
Сервер хранит сессии в базе данных:
┌─────────────────────────────────┐
│ Session ID │ User ID │ Active   │
├────────────┼─────────┼──────────┤
│ abc123     │ 1       │ true     │
│ xyz789     │ 2       │ true     │
└─────────────────────────────────┘

Для отзыва:
UPDATE sessions SET active = false WHERE session_id = 'abc123';

При каждом запросе:
SELECT * FROM sessions WHERE session_id = ? AND active = true;
```

**JWT подход (наш текущий):**
```
Сервер НЕ хранит токены!
Токен содержит ВСЕ данные внутри себя.

При каждом запросе:
1. Проверяем подпись ✅
2. Проверяем срок действия ✅
3. Все! Нет обращения к БД!

Проблема: Нет записи в БД → Нечего удалить!
```

## 💡 Решения

### Решение 1: Черный список (Token Blacklist) ⭐ Рекомендуется

#### Как работает

```
┌─────────────────────────────────────────────────┐
│ BLACKLIST (Черный список отозванных токенов)   │
├─────────────────────────────────────────────────┤
│ Token (или JTI)     │ Expires At           │
├────────────────────┼──────────────────────┤
│ abc123...          │ 2025-12-05 10:15     │
│ xyz789...          │ 2025-12-05 11:30     │
└─────────────────────────────────────────────────┘

При каждом запросе:
1. Проверяем подпись ✅
2. Проверяем срок действия ✅
3. НОВОЕ: Проверяем, нет ли в blacklist ✅
```

#### Реализация на сервере

```go
// Добавляем к структуре сервера
type AuthServer struct {
    // ... существующие поля ...
    blacklistedTokens map[string]time.Time // token -> expires_at
    mu                sync.RWMutex
}

// Метод для отзыва токена
func (s *AuthServer) RevokeToken(token string, expiresAt time.Time) {
    s.mu.Lock()
    defer s.mu.Unlock()

    // Добавляем в черный список
    s.blacklistedTokens[token] = expiresAt

    log.Printf("🚫 Токен отозван: %s...", token[:20])
}

// Проверка при каждом запросе
func (s *AuthServer) isTokenBlacklisted(token string) bool {
    s.mu.RLock()
    defer s.mu.RUnlock()

    expiresAt, exists := s.blacklistedTokens[token]
    if !exists {
        return false // Не в черном списке
    }

    // Проверяем, не истек ли срок хранения в blacklist
    if time.Now().After(expiresAt) {
        // Токен и так уже истек, можем удалить из blacklist
        delete(s.blacklistedTokens, token)
        return false
    }

    return true // В черном списке!
}

// Обновляем GetProfile
func (s *AuthServer) GetProfile(ctx context.Context, req *pb.GetProfileRequest) (*pb.GetProfileResponse, error) {
    // 1. Проверка наличия токена
    if req.AccessToken == "" {
        return &pb.GetProfileResponse{
            Success: false,
            Message: "Access токен обязателен",
        }, nil
    }

    // 2. НОВОЕ: Проверка черного списка
    if s.isTokenBlacklisted(req.AccessToken) {
        log.Printf("⚠️  Попытка использовать отозванный токен!")
        return &pb.GetProfileResponse{
            Success: false,
            Message: "Токен был отозван. Пожалуйста, войдите заново",
        }, nil
    }

    // 3. Остальные проверки...
    user, err := s.extractUserFromToken(req.AccessToken)
    // ...
}
```

#### Метод Logout (выход из системы)

```go
// Добавляем в proto файл
message LogoutRequest {
  string access_token = 1;
  string refresh_token = 2;
}

message LogoutResponse {
  bool success = 1;
  string message = 2;
}

// Реализация
func (s *AuthServer) Logout(ctx context.Context, req *pb.LogoutRequest) (*pb.LogoutResponse, error) {
    log.Printf("Получен запрос на выход из системы")

    s.mu.Lock()
    defer s.mu.Unlock()

    // 1. Удаляем refresh токен из БД
    delete(s.refreshTokens, req.RefreshToken)

    // 2. Добавляем access токен в blacklist
    // Парсим токен чтобы узнать когда он истекает
    token, err := jwt.ParseWithClaims(req.AccessToken, &JWTClaims{},
        func(token *jwt.Token) (interface{}, error) {
            return s.jwtSecret, nil
        })

    if err == nil && token.Valid {
        claims := token.Claims.(*JWTClaims)
        s.blacklistedTokens[req.AccessToken] = claims.ExpiresAt.Time
        log.Printf("Access токен добавлен в blacklist до %v", claims.ExpiresAt.Time)
    }

    log.Printf("✅ Пользователь успешно вышел из системы")

    return &pb.LogoutResponse{
        Success: true,
        Message: "Вы успешно вышли из системы",
    }, nil
}
```

#### Метод для отзыва всех токенов пользователя

```go
// Добавляем в proto
message RevokeAllTokensRequest {
  int64 user_id = 1;  // ID пользователя для отзыва
  string admin_token = 2;  // Токен администратора
}

// Реализация
func (s *AuthServer) RevokeAllUserTokens(ctx context.Context, req *pb.RevokeAllTokensRequest) (*pb.Response, error) {
    log.Printf("🚨 Запрос на отзыв всех токенов пользователя %d", req.UserId)

    s.mu.Lock()
    defer s.mu.Unlock()

    // 1. Удаляем все refresh токены пользователя
    deletedCount := 0
    for token, data := range s.refreshTokens {
        if data.UserID == req.UserId {
            delete(s.refreshTokens, token)
            deletedCount++
        }
    }

    log.Printf("🗑️  Удалено %d refresh токенов", deletedCount)

    // 2. Для access токенов: нужен версионинг (см. Решение 3)

    return &pb.Response{
        Success: true,
        Message: fmt.Sprintf("Отозвано %d токенов. Access токены истекут в течение 15 минут.", deletedCount),
    }, nil
}
```

#### Автоматическая очистка blacklist

```go
// Периодическая очистка истекших токенов из blacklist
func (s *AuthServer) startBlacklistCleanup() {
    ticker := time.NewTicker(1 * time.Hour)
    go func() {
        for range ticker.C {
            s.cleanupBlacklist()
        }
    }()
}

func (s *AuthServer) cleanupBlacklist() {
    s.mu.Lock()
    defer s.mu.Unlock()

    now := time.Now()
    removed := 0

    for token, expiresAt := range s.blacklistedTokens {
        if now.After(expiresAt) {
            delete(s.blacklistedTokens, token)
            removed++
        }
    }

    if removed > 0 {
        log.Printf("🧹 Очищено %d истекших токенов из blacklist", removed)
    }
}

// В main()
func main() {
    // ...
    authServer := NewAuthServer("my-super-secret-key")

    // Запускаем очистку blacklist
    authServer.startBlacklistCleanup()

    // ...
}
```

**Плюсы:**
- ✅ Мгновенный отзыв токенов
- ✅ Простая реализация
- ✅ Работает с существующими токенами

**Минусы:**
- ❌ Нужно проверять каждый запрос (обращение к БД/памяти)
- ❌ Blacklist растет при активном использовании

---

### Решение 2: Только Refresh токены (Текущая реализация)

#### Как работает сейчас

```go
// Удаляем refresh токен
delete(s.refreshTokens, refreshToken)

// Access токен продолжает работать до истечения!
```

**Таймлайн:**
```
10:00 → Администратор удаляет refresh токен
10:00-10:15 → Access токен ВСЕ ЕЩЕ работает ⚠️
10:15 → Access токен истекает
        Пользователь НЕ МОЖЕТ обновить (нет refresh токена)
        Доступ заблокирован ✅
```

**Плюсы:**
- ✅ Не нужна проверка blacklist
- ✅ Простота реализации
- ✅ Stateless access токены

**Минусы:**
- ❌ Окно уязвимости до 15 минут
- ❌ НЕ подходит для критичных ситуаций

---

### Решение 3: Версионирование токенов ⭐ Лучшее для production

#### Концепция

```go
// В базе данных хранится версия токенов для каждого пользователя
type User struct {
    ID           int64
    Username     string
    TokenVersion int  // ← Новое поле!
}

// В JWT токен добавляем версию
type JWTClaims struct {
    UserID       int64  `json:"user_id"`
    Username     string `json:"username"`
    TokenVersion int    `json:"token_version"`  // ← Новое!
    jwt.RegisteredClaims
}
```

#### Реализация

```go
// Генерация токена с версией
func (s *AuthServer) generateAccessToken(user *User) (string, error) {
    claims := JWTClaims{
        UserID:       user.ID,
        Username:     user.Username,
        TokenVersion: user.TokenVersion,  // ← Версия из БД
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(AccessTokenExpiry)),
            IssuedAt:  jwt.NewNumericDate(time.Now()),
            Issuer:    "auth-service",
            Subject:   "access",
        },
    }

    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString(s.jwtSecret)
}

// Проверка версии
func (s *AuthServer) extractUserFromToken(tokenString string) (*User, error) {
    token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{},
        func(token *jwt.Token) (interface{}, error) {
            if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
                return nil, fmt.Errorf("неожиданный метод подписи")
            }
            return s.jwtSecret, nil
        })

    if err != nil {
        return nil, err
    }

    claims := token.Claims.(*JWTClaims)

    // Получаем пользователя из БД
    s.mu.RLock()
    user, exists := s.usersByID[claims.UserID]
    s.mu.RUnlock()

    if !exists {
        return nil, fmt.Errorf("пользователь не найден")
    }

    // ПРОВЕРКА ВЕРСИИ!
    if claims.TokenVersion != user.TokenVersion {
        return nil, fmt.Errorf("версия токена устарела (текущая: %d, в токене: %d)",
            user.TokenVersion, claims.TokenVersion)
    }

    return user, nil
}

// Отзыв ВСЕХ токенов пользователя
func (s *AuthServer) RevokeAllUserTokens(userID int64) error {
    s.mu.Lock()
    defer s.mu.Unlock()

    user, exists := s.usersByID[userID]
    if !exists {
        return fmt.Errorf("пользователь не найден")
    }

    // Увеличиваем версию токена
    user.TokenVersion++

    log.Printf("🔄 Версия токенов пользователя %s увеличена до %d. Все старые токены недействительны!",
        user.Username, user.TokenVersion)

    // Удаляем refresh токены
    for token, data := range s.refreshTokens {
        if data.UserID == userID {
            delete(s.refreshTokens, token)
        }
    }

    return nil
}
```

#### Использование

```
10:00 → Пользователь получает токен (version = 1)
10:05 → Администратор отзывает все токены
        → user.TokenVersion = 2
10:06 → Пользователь пытается сделать запрос
        → Токен имеет version = 1
        → user.TokenVersion = 2
        → 1 != 2 → ОТКЛОНЕНО! ✅
```

**Плюсы:**
- ✅ Мгновенный отзыв ВСЕХ токенов пользователя
- ✅ Одно поле в БД (token_version)
- ✅ Нет растущего blacklist
- ✅ Работает для всех токенов сразу

**Минусы:**
- ❌ Нужна проверка версии в БД при каждом запросе
- ❌ Немного сложнее реализация

---

### Решение 4: Короткие токены

#### Стратегия

```go
const (
    AccessTokenExpiry  = 2 * time.Minute  // 2 минуты вместо 15!
    RefreshTokenExpiry = 7 * 24 * time.Hour
)
```

**Результат:**
- Максимальное окно уязвимости: 2 минуты
- Более частые обновления (каждые 2 мин)
- Но пользователь этого не замечает (автоматически)

**Плюсы:**
- ✅ Малое окно уязвимости
- ✅ Не нужен blacklist
- ✅ Простота

**Минусы:**
- ❌ Больше нагрузка на сервер (частые обновления)
- ❌ Все равно есть окно (2 мин)

---

### Решение 5: Гибридный подход ⭐ Оптимальный

Комбинация Blacklist + Версионирование + Короткие токены

```go
// Структура
type AuthServer struct {
    users             map[string]*User
    usersByID         map[int64]*User
    refreshTokens     map[string]*RefreshTokenData
    blacklistedTokens map[string]time.Time  // ← Blacklist
    mu                sync.RWMutex
}

type User struct {
    ID           int64
    Username     string
    TokenVersion int  // ← Версионирование
}

const (
    AccessTokenExpiry  = 5 * time.Minute  // ← Короткие токены
    RefreshTokenExpiry = 7 * 24 * time.Hour
)

// При проверке токена
func (s *AuthServer) validateToken(tokenString string) (*User, error) {
    // 1. Проверка blacklist (быстрая)
    if s.isTokenBlacklisted(tokenString) {
        return nil, fmt.Errorf("токен отозван")
    }

    // 2. Проверка подписи и парсинг
    token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, ...)
    if err != nil {
        return nil, err
    }

    // 3. Проверка версии (защита от старых токенов)
    claims := token.Claims.(*JWTClaims)
    user, exists := s.usersByID[claims.UserID]
    if !exists {
        return nil, fmt.Errorf("пользователь не найден")
    }

    if claims.TokenVersion != user.TokenVersion {
        return nil, fmt.Errorf("версия токена устарела")
    }

    return user, nil
}
```

**Когда использовать что:**

```
Обычный выход (logout):
→ Используем blacklist для текущего токена
→ Удаляем refresh токен

Подозрительная активность:
→ Увеличиваем TokenVersion
→ Все токены пользователя мгновенно невалидны

Критическая ситуация (взлом):
→ Увеличиваем TokenVersion
→ Добавляем все известные токены в blacklist
→ Короткие токены (5 мин) минимизируют окно
```

## 📊 Сравнение решений

| Решение | Скорость отзыва | Сложность | Нагрузка на БД | Рекомендация |
|---------|----------------|-----------|----------------|--------------|
| Blacklist | Мгновенно | Средняя | Каждый запрос | ⭐⭐⭐⭐ |
| Только Refresh | До 15 мин | Низкая | Нет | ⭐⭐ |
| Версионирование | Мгновенно | Средняя | Каждый запрос | ⭐⭐⭐⭐⭐ |
| Короткие токены | До 2 мин | Низкая | Нет (но чаще refresh) | ⭐⭐⭐ |
| Гибридный | Мгновенно | Высокая | Каждый запрос | ⭐⭐⭐⭐⭐ |

## 🎯 Рекомендации

### Для разных типов приложений

**Социальная сеть:**
- Решение: Только Refresh
- Окно: 15 минут приемлемо
- Простота важнее

**E-commerce:**
- Решение: Blacklist
- Мгновенный отзыв при подозрительной активности
- Баланс безопасности и простоты

**Банковское приложение:**
- Решение: Гибридный (Blacklist + Версионирование)
- Короткие токены (2-5 мин)
- Максимальная безопасность

**Корпоративная система:**
- Решение: Версионирование
- Централизованное управление доступом
- Отзыв при увольнении

## 💻 Пример использования

### Сценарий: Подозрительная активность

```go
// Администратор заметил странное поведение
func handleSuspiciousActivity(userID int64) {
    log.Printf("🚨 Обнаружена подозрительная активность пользователя %d", userID)

    // 1. Отзываем ВСЕ токены (версионирование)
    authServer.RevokeAllUserTokens(userID)

    // 2. Уведомляем пользователя
    sendEmail(userID, "Ваша сессия была завершена по соображениям безопасности")

    // 3. Логируем инцидент
    securityLog.Log("User %d - all tokens revoked - suspicious activity", userID)
}
```

### Сценарий: Обычный выход

```go
// Пользователь нажал "Выйти"
func handleLogout(accessToken, refreshToken string) {
    // 1. Добавляем access токен в blacklist
    authServer.BlacklistToken(accessToken)

    // 2. Удаляем refresh токен
    authServer.DeleteRefreshToken(refreshToken)

    log.Printf("✅ Пользователь вышел из системы")
}
```

## 🎓 Выводы

**Мгновенный отзыв токенов возможен!**

1. ✅ **Blacklist** - простое решение для logout
2. ✅ **Версионирование** - мощное решение для отзыва всех токенов
3. ✅ **Гибридный подход** - максимальная безопасность и гибкость
4. ✅ **Короткие токены** - уменьшают окно уязвимости

**Выбирайте в зависимости от:**
- Требований безопасности
- Сложности реализации
- Нагрузки на сервер
- Типа приложения

Для большинства приложений **Blacklist + Версионирование** - оптимальный выбор!
