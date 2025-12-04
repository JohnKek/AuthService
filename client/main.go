package main

import (
	"context"
	"log"
	"time"

	pb "awesomeProject2/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	// Устанавливаем соединение с gRPC сервером
	// grpc.WithTransportCredentials(insecure.NewCredentials()) - используем незашифрованное соединение
	// В production следует использовать TLS для защиты данных при передаче
	conn, err := grpc.NewClient("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Не удалось подключиться к серверу: %v", err)
	}
	defer conn.Close() // Закрываем соединение при выходе из функции

	// Создаем клиент для нашего сервиса
	client := pb.NewAuthServiceClient(conn)

	// Создаем контекст с таймаутом
	// Если операция займет больше 5 секунд, она будет отменена
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	log.Println("=== Демонстрация Access и Refresh токенов ===\n")

	// ========================================
	// 1. РЕГИСТРАЦИЯ НОВОГО ПОЛЬЗОВАТЕЛЯ
	// ========================================
	log.Println("📝 Шаг 1: Регистрация нового пользователя")
	registerReq := &pb.RegisterRequest{
		Username: "maria_ivanova",
		Password: "securePassword456",
		Email:    "maria@example.com",
	}

	registerResp, err := client.Register(ctx, registerReq)
	if err != nil {
		log.Fatalf("Ошибка при регистрации: %v", err)
	}

	if registerResp.Success {
		log.Printf("✅ Регистрация успешна!")
		log.Printf("   User ID: %d", registerResp.UserId)
		log.Printf("   Username: %s", registerResp.Username)
		log.Printf("   Access Token: %s...", truncate(registerResp.AccessToken, 50))
		log.Printf("   Refresh Token: %s...", truncate(registerResp.RefreshToken, 50))
		log.Printf("   Access Token истекает через: %d секунд", registerResp.ExpiresIn)
		log.Printf("   Message: %s\n", registerResp.Message)
	} else {
		log.Printf("❌ Регистрация не удалась: %s\n", registerResp.Message)
		return
	}

	// Сохраняем токены
	accessToken := registerResp.AccessToken
	refreshToken := registerResp.RefreshToken

	// ========================================
	// 2. ПРОВЕРКА ACCESS ТОКЕНА
	// ========================================
	log.Println("🔐 Шаг 2: Проверка валидности access токена")
	validateReq := &pb.ValidateRequest{
		Token: accessToken,
	}

	validateResp, err := client.ValidateToken(ctx, validateReq)
	if err != nil {
		log.Fatalf("Ошибка при проверке токена: %v", err)
	}

	if validateResp.Valid {
		log.Printf("✅ Access токен валиден!")
		log.Printf("   User ID: %d", validateResp.UserId)
		log.Printf("   Username: %s\n", validateResp.Username)
	} else {
		log.Printf("❌ Access токен невалиден: %s\n", validateResp.Message)
	}

	// ========================================
	// 2.1. ЗАЩИЩЕННЫЙ ЗАПРОС - GetProfile
	// ========================================
	log.Println("🔒 Шаг 2.1: Защищенный запрос - получение профиля (требует токен)")
	log.Println("   Это демонстрирует, как работают защищенные эндпоинты\n")

	profileReq := &pb.GetProfileRequest{
		AccessToken: accessToken,
	}

	profileResp, err := client.GetProfile(ctx, profileReq)
	if err != nil {
		log.Fatalf("Ошибка при получении профиля: %v", err)
	}

	if profileResp.Success {
		log.Printf("✅ Профиль успешно получен!")
		log.Printf("   User ID: %d", profileResp.UserId)
		log.Printf("   Username: %s", profileResp.Username)
		log.Printf("   Email: %s", profileResp.Email)
		log.Printf("   Создан: %s", profileResp.CreatedAt)
		log.Printf("   Message: %s\n", profileResp.Message)
	} else {
		log.Printf("❌ Ошибка получения профиля: %s\n", profileResp.Message)
	}

	// ========================================
	// 2.2. ПОПЫТКА БЕЗ ТОКЕНА
	// ========================================
	log.Println("🚫 Шаг 2.2: Попытка доступа БЕЗ токена (должна провалиться)")

	noTokenReq := &pb.GetProfileRequest{
		AccessToken: "", // Пустой токен!
	}

	noTokenResp, err := client.GetProfile(ctx, noTokenReq)
	if err != nil {
		log.Fatalf("Ошибка при запросе без токена: %v", err)
	}

	if !noTokenResp.Success {
		log.Printf("✅ Ожидаемая ошибка: %s", noTokenResp.Message)
		log.Printf("   Сервер правильно отклонил запрос без токена!\n")
	} else {
		log.Printf("⚠️  Неожиданно: запрос без токена прошел\n")
	}

	// ========================================
	// 2.3. ПОПЫТКА С НЕВАЛИДНЫМ ТОКЕНОМ
	// ========================================
	log.Println("🚫 Шаг 2.3: Попытка с невалидным токеном")

	fakeTokenReq := &pb.GetProfileRequest{
		AccessToken: "fake.invalid.token",
	}

	fakeTokenResp, err := client.GetProfile(ctx, fakeTokenReq)
	if err != nil {
		log.Fatalf("Ошибка при запросе с фейковым токеном: %v", err)
	}

	if !fakeTokenResp.Success {
		log.Printf("✅ Ожидаемая ошибка: %s\n", fakeTokenResp.Message)
	} else {
		log.Printf("⚠️  Неожиданно: невалидный токен прошел проверку\n")
	}

	// ========================================
	// 3. ВХОД С ТЕМ ЖЕ ПОЛЬЗОВАТЕЛЕМ
	// ========================================
	log.Println("🔑 Шаг 3: Вход с учетными данными (получение новых токенов)")
	loginReq := &pb.LoginRequest{
		Username: "maria_ivanova",
		Password: "securePassword456",
	}

	loginResp, err := client.Login(ctx, loginReq)
	if err != nil {
		log.Fatalf("Ошибка при входе: %v", err)
	}

	if loginResp.Success {
		log.Printf("✅ Вход успешен!")
		log.Printf("   Новый Access Token: %s...", truncate(loginResp.AccessToken, 50))
		log.Printf("   Новый Refresh Token: %s...", truncate(loginResp.RefreshToken, 50))
		log.Printf("   Message: %s\n", loginResp.Message)

		// Обновляем токены
		accessToken = loginResp.AccessToken
		refreshToken = loginResp.RefreshToken
	} else {
		log.Printf("❌ Вход не удался: %s\n", loginResp.Message)
		return
	}

	// ========================================
	// 4. ИСПОЛЬЗОВАНИЕ REFRESH ТОКЕНА
	// ========================================
	log.Println("🔄 Шаг 4: Использование refresh токена для получения нового access токена")
	log.Println("   (Обычно это происходит, когда access токен истек)")
	log.Println("   В production: access токен живет 15 минут, refresh - 7 дней")
	log.Println("   Для демонстрации: используем refresh токен сразу\n")

	// Небольшая пауза для наглядности
	time.Sleep(2 * time.Second)

	refreshReq := &pb.RefreshRequest{
		RefreshToken: refreshToken,
	}

	refreshResp, err := client.RefreshToken(ctx, refreshReq)
	if err != nil {
		log.Fatalf("Ошибка при обновлении токена: %v", err)
	}

	if refreshResp.Success {
		log.Printf("✅ Токены успешно обновлены!")
		log.Printf("   Новый Access Token: %s...", truncate(refreshResp.AccessToken, 50))
		log.Printf("   Новый Refresh Token: %s...", truncate(refreshResp.RefreshToken, 50))
		log.Printf("   Expires In: %d секунд", refreshResp.ExpiresIn)
		log.Printf("   Message: %s", refreshResp.Message)
		log.Printf("\n   ⚠️  Обратите внимание: Старый refresh токен больше не работает!")
		log.Printf("   Это называется 'Refresh Token Rotation' - защита от кражи\n")

		// Обновляем токены
		oldRefreshToken := refreshToken
		accessToken = refreshResp.AccessToken
		refreshToken = refreshResp.RefreshToken

		// ========================================
		// 5. ПОПЫТКА ИСПОЛЬЗОВАТЬ СТАРЫЙ REFRESH ТОКЕН
		// ========================================
		log.Println("🚫 Шаг 5: Попытка использовать старый refresh токен (должна провалиться)")
		oldRefreshReq := &pb.RefreshRequest{
			RefreshToken: oldRefreshToken,
		}

		oldRefreshResp, err := client.RefreshToken(ctx, oldRefreshReq)
		if err != nil {
			log.Fatalf("Ошибка при обновлении с старым токеном: %v", err)
		}

		if !oldRefreshResp.Success {
			log.Printf("✅ Ожидаемая ошибка: %s", oldRefreshResp.Message)
			log.Printf("   Старый токен правильно отклонен сервером!\n")
		} else {
			log.Printf("⚠️  Неожиданно: старый токен все еще работает\n")
		}

		// ========================================
		// 6. ПРОВЕРКА НОВОГО ACCESS ТОКЕНА
		// ========================================
		log.Println("🔐 Шаг 6: Проверка нового access токена")
		newValidateReq := &pb.ValidateRequest{
			Token: accessToken,
		}

		newValidateResp, err := client.ValidateToken(ctx, newValidateReq)
		if err != nil {
			log.Fatalf("Ошибка при проверке нового токена: %v", err)
		}

		if newValidateResp.Valid {
			log.Printf("✅ Новый access токен валиден!")
			log.Printf("   User ID: %d", newValidateResp.UserId)
			log.Printf("   Username: %s\n", newValidateResp.Username)
		} else {
			log.Printf("❌ Новый токен невалиден: %s\n", newValidateResp.Message)
		}

		// ========================================
		// 7. ДЕМОНСТРАЦИЯ МНОЖЕСТВЕННОГО ОБНОВЛЕНИЯ
		// ========================================
		log.Println("🔄 Шаг 7: Множественное обновление токенов (эмуляция длительной сессии)")
		log.Println("   В реальном приложении это происходит автоматически каждые 15 минут\n")

		for i := 1; i <= 3; i++ {
			time.Sleep(1 * time.Second)
			log.Printf("   Обновление #%d:", i)

			multiRefreshReq := &pb.RefreshRequest{
				RefreshToken: refreshToken,
			}

			multiRefreshResp, err := client.RefreshToken(ctx, multiRefreshReq)
			if err != nil {
				log.Fatalf("   Ошибка при обновлении #%d: %v", i, err)
			}

			if multiRefreshResp.Success {
				accessToken = multiRefreshResp.AccessToken
				refreshToken = multiRefreshResp.RefreshToken
				log.Printf("   ✅ Access токен обновлен: %s...", truncate(accessToken, 40))
				log.Printf("   ✅ Refresh токен обновлен: %s...\n", truncate(refreshToken, 40))
			} else {
				log.Printf("   ❌ Ошибка: %s\n", multiRefreshResp.Message)
				break
			}
		}

	} else {
		log.Printf("❌ Обновление токена не удалось: %s\n", refreshResp.Message)
	}

	// ========================================
	// ИТОГИ
	// ========================================
	log.Println("\n=== Тестирование завершено ===")
	log.Println("\n📚 Ключевые моменты:")
	log.Println("1. Access токен живет короткое время (15 мин) - минимизирует риск при краже")
	log.Println("2. Refresh токен живет долго (7 дней) - удобство для пользователя")
	log.Println("3. Refresh токены хранятся на сервере - можно отозвать")
	log.Println("4. Refresh Token Rotation - старый токен удаляется при обновлении")
	log.Println("5. Пользователь не замечает обновление - происходит автоматически")
	log.Println("6. Защищенные эндпоинты требуют валидный access токен")
	log.Println("\n🔒 Безопасность:")
	log.Println("- Access токен украден → Работает только 15 минут")
	log.Println("- Refresh токен украден → Можно удалить из базы данных")
	log.Println("- Попытка повторного использования → Обнаружение кражи")
	log.Println("- Запрос без токена → Отклоняется сервером")
	log.Println("- Невалидный токен → Отклоняется сервером")
	log.Println("\n💡 В реальном приложении:")
	log.Println("- Access токен → Хранится в памяти (JavaScript переменная)")
	log.Println("- Refresh токен → HttpOnly cookie или Secure Storage")
	log.Println("- Клиент автоматически обновляет при ошибке 401 Unauthorized")
	log.Println("- Все API эндпоинты защищены проверкой токена")
	log.Println("- Токен передается в заголовке Authorization: Bearer <token>")
}

// truncate обрезает строку до указанной длины и добавляет многоточие
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
