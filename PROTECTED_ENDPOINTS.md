# 🔒 Защищенные эндпоинты: Полное руководство

## 📚 Что такое защищенный эндпоинт?

**Защищенный эндпоинт** - это API метод, который требует авторизации для выполнения. Без валидного токена доступа сервер отклонит запрос.

### Примеры из реальной жизни

**Незащищенные эндпоинты** (публичные):
- `POST /login` - вход в систему
- `POST /register` - регистрация
- `GET /public/articles` - список публичных статей
- `GET /health` - проверка статуса сервера

**Защищенные эндпоинты** (требуют авторизации):
- `GET /profile` - получение профиля пользователя
- `PUT /profile` - обновление профиля
- `GET /orders` - список заказов пользователя
- `POST /logout` - выход из системы
- `DELETE /account` - удаление аккаунта

## 🔐 Как работает защита

### Схема процесса

```
┌─────────┐                                    ┌─────────┐
│ Клиент  │                                    │ Сервер  │
└────┬────┘                                    └────┬────┘
     │                                              │
     │ 1. GET /profile                              │
     │    Header: Authorization: Bearer <token>     │
     │────────────────────────────────────────────> │
     │                                              │
     │                        2. Извлечение токена  │
     │                           из заголовка       │
     │                                              │
     │                        3. Проверка токена:   │
     │                           - Подпись валидна? │
     │                           - Не истек?        │
     │                           - Пользователь     │
     │                             существует?      │
     │                                              │
     │                        4. ✅ Все проверки    │
     │                           пройдены           │
     │                                              │
     │ 5. 200 OK                                    │
     │    { user_id, username, email, ... }         │
     │ <──────────────────────────────────────────  │
     │                                              │
```

### Если токен невалиден

```
┌─────────┐                                    ┌─────────┐
│ Клиент  │                                    │ Сервер  │
└────┬────┘                                    └────┬────┘
     │                                              │
     │ 1. GET /profile                              │
     │    Header: Authorization: Bearer invalid     │
     │────────────────────────────────────────────> │
     │                                              │
     │                        2. Проверка токена    │
     │                           ❌ Невалиден       │
     │                                              │
     │ 3. 401 Unauthorized                          │
     │    { error: "Invalid token" }                │
     │ <──────────────────────────────────────────  │
     │                                              │
     │ 4. Клиент использует refresh токен           │
     │    для получения нового access токена        │
     │                                              │
     │ 5. Повторяет запрос с новым токеном          │
     │                                              │
```

## 💻 Реализация на сервере

### Шаг 1: Извлечение токена из запроса

В нашем примере токен передается в теле запроса:

```go
func (s *AuthServer) GetProfile(ctx context.Context, req *pb.GetProfileRequest) (*pb.GetProfileResponse, error) {
    // Проверка наличия токена
    if req.AccessToken == "" {
        return &pb.GetProfileResponse{
            Success: false,
            Message: "Access токен обязателен",
        }, nil
    }

    // ...
}
```

**В реальных HTTP API токен обычно в заголовке:**
```
Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
```

### Шаг 2: Валидация токена

```go
func (s *AuthServer) extractUserFromToken(tokenString string) (*User, error) {
    // 1. Парсим JWT токен
    token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
        // 2. Проверяем алгоритм подписи
        if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
            return nil, fmt.Errorf("неожиданный метод подписи")
        }
        return s.jwtSecret, nil
    })

    if err != nil {
        return nil, fmt.Errorf("ошибка парсинга токена: %w", err)
    }

    // 3. Извлекаем claims
    claims, ok := token.Claims.(*JWTClaims)
    if !ok || !token.Valid {
        return nil, fmt.Errorf("невалидный токен")
    }

    // 4. Проверяем тип токена (access, не refresh)
    if claims.Subject != "access" {
        return nil, fmt.Errorf("ожидался access токен")
    }

    // 5. Находим пользователя
    user, exists := s.usersByID[claims.UserID]
    if !exists {
        return nil, fmt.Errorf("пользователь не найден")
    }

    return user, nil
}
```

### Шаг 3: Выполнение бизнес-логики

```go
// После успешной валидации выполняем запрашиваемую операцию
currentUser, exists := s.usersByID[user.ID]
if !exists {
    return &pb.GetProfileResponse{
        Success: false,
        Message: "Пользователь не найден",
    }, nil
}

// Возвращаем данные профиля
return &pb.GetProfileResponse{
    Success:   true,
    UserId:    currentUser.ID,
    Username:  currentUser.Username,
    Email:     currentUser.Email,
    CreatedAt: currentUser.CreatedAt.Format(time.RFC3339),
    Message:   "Профиль успешно получен",
}, nil
```

## 🚀 Использование на клиенте

### С валидным токеном

```go
// Запрос с валидным access токеном
profileReq := &pb.GetProfileRequest{
    AccessToken: accessToken, // Токен, полученный при входе
}

profileResp, err := client.GetProfile(ctx, profileReq)
if err != nil {
    log.Fatalf("Ошибка: %v", err)
}

if profileResp.Success {
    log.Printf("✅ Профиль получен!")
    log.Printf("Username: %s", profileResp.Username)
    log.Printf("Email: %s", profileResp.Email)
}
```

### Без токена

```go
// Попытка запроса БЕЗ токена
noTokenReq := &pb.GetProfileRequest{
    AccessToken: "", // Пустой токен
}

noTokenResp, err := client.GetProfile(ctx, noTokenReq)

// Результат: Success = false
// Message: "Access токен обязателен"
```

### С невалидным токеном

```go
// Попытка с поддельным токеном
fakeReq := &pb.GetProfileRequest{
    AccessToken: "fake.invalid.token",
}

fakeResp, err := client.GetProfile(ctx, fakeReq)

// Результат: Success = false
// Message: "Невалидный токен: ошибка парсинга токена..."
```

## 🔒 Типы проверок безопасности

### 1. Наличие токена

```
Запрос → Есть ли токен?
           │
           ├─ Да → Продолжить
           └─ Нет → 401 Unauthorized
```

### 2. Валидность подписи

```
Токен → Правильно ли подписан?
          │
          ├─ Да → Продолжить
          └─ Нет → 401 Unauthorized
```

Токен подписывается секретным ключом сервера. Злоумышленник не может создать валидный токен без этого ключа.

### 3. Срок действия

```
Токен → Не истек?
          │
          ├─ Да → Продолжить
          └─ Нет → 401 Token Expired
```

Access токены живут 15 минут. После истечения нужно обновить через refresh токен.

### 4. Существование пользователя

```
User ID из токена → Пользователь существует в БД?
                      │
                      ├─ Да → Продолжить
                      └─ Нет → 404 User Not Found
```

Проверяем, что пользователь не был удален после создания токена.

### 5. Тип токена

```
Токен → Это access токен (не refresh)?
          │
          ├─ Да → Продолжить
          └─ Нет → 400 Bad Request
```

Refresh токен нельзя использовать для доступа к защищенным эндпоинтам.

## 🎯 Практические сценарии

### Сценарий 1: Успешный запрос

```
1. Пользователь входит → Получает access токен
2. Пользователь запрашивает свой профиль
3. Клиент отправляет токен вместе с запросом
4. Сервер проверяет токен → ✅ Валиден
5. Сервер возвращает данные профиля
```

### Сценарий 2: Истекший токен

```
1. Access токен истек (прошло > 15 минут)
2. Клиент пытается получить профиль
3. Сервер проверяет токен → ❌ Истек
4. Сервер возвращает 401 Token Expired
5. Клиент автоматически использует refresh токен
6. Получает новый access токен
7. Повторяет запрос → ✅ Успех
```

### Сценарий 3: Украденный токен

```
1. Злоумышленник украл access токен
2. Пытается получить доступ к профилю
3. Сервер проверяет токен → ✅ Валиден (пока не истек)
4. Злоумышленник получает данные

⏰ Через 15 минут:
5. Access токен истекает
6. Злоумышленник НЕ МОЖЕТ обновить (нет refresh токена)
7. Доступ заблокирован

🔒 Решение: Короткий срок жизни access токена минимизирует ущерб
```

### Сценарий 4: Попытка использовать refresh токен

```
1. Злоумышленник пытается использовать refresh токен
   для доступа к GetProfile
2. Сервер проверяет тип токена → ❌ Это refresh, не access
3. Запрос отклоняется
4. Злоумышленник НЕ получает доступ

🔒 Разделение токенов по назначению
```

## 🛠️ Middleware паттерн (для HTTP API)

В реальных REST API используется middleware для проверки токенов:

```go
// Middleware для проверки авторизации
func AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        // 1. Извлекаем токен из заголовка
        authHeader := r.Header.Get("Authorization")
        if authHeader == "" {
            http.Error(w, "Missing authorization header", 401)
            return
        }

        // 2. Проверяем формат "Bearer <token>"
        parts := strings.Split(authHeader, " ")
        if len(parts) != 2 || parts[0] != "Bearer" {
            http.Error(w, "Invalid authorization header", 401)
            return
        }

        token := parts[1]

        // 3. Валидируем токен
        user, err := extractUserFromToken(token)
        if err != nil {
            http.Error(w, "Invalid token", 401)
            return
        }

        // 4. Добавляем пользователя в контекст
        ctx := context.WithValue(r.Context(), "user", user)

        // 5. Вызываем следующий обработчик
        next.ServeHTTP(w, r.WithContext(ctx))
    }
}

// Использование
http.HandleFunc("/profile", AuthMiddleware(getProfileHandler))
http.HandleFunc("/orders", AuthMiddleware(getOrdersHandler))
```

## 📊 Сравнение подходов

### Подход 1: Токен в параметре запроса (gRPC)

```protobuf
message GetProfileRequest {
  string access_token = 1;
}
```

**Плюсы:**
- Просто для демонстрации
- Явное указание токена

**Минусы:**
- Токен в каждом запросе явно
- Не стандартный подход для HTTP

### Подход 2: Токен в метаданных (gRPC)

```go
// Клиент
md := metadata.Pairs("authorization", "Bearer "+accessToken)
ctx := metadata.NewOutgoingContext(context.Background(), md)

// Сервер
md, ok := metadata.FromIncomingContext(ctx)
authHeader := md.Get("authorization")
```

**Плюсы:**
- Стандартный подход для gRPC
- Токен не смешивается с бизнес-данными

**Минусы:**
- Чуть сложнее в реализации

### Подход 3: HTTP заголовок (REST API)

```
Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
```

**Плюсы:**
- Стандарт индустрии
- Поддерживается всеми HTTP клиентами
- Прозрачная авторизация

**Минусы:**
- Только для HTTP/REST

## 🎓 Выводы

**Защищенные эндпоинты - это:**

1. ✅ **Контроль доступа** - только авторизованные пользователи
2. ✅ **Безопасность** - проверка каждого запроса
3. ✅ **Идентификация** - знаем, кто делает запрос
4. ✅ **Аудит** - можем логировать действия пользователя

**Ключевые принципы:**

- Всегда проверяйте токен перед выполнением операции
- Не доверяйте данным из токена без валидации подписи
- Используйте короткоживущие access токены
- Логируйте попытки несанкционированного доступа
- Возвращайте понятные сообщения об ошибках

**В production добавьте:**

- Rate limiting (ограничение частоты запросов)
- IP whitelist/blacklist
- Логирование всех запросов
- Мониторинг подозрительной активности
- Автоматическую блокировку при множественных неудачных попытках
