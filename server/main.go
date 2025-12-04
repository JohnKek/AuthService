package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"awesomeProject2/database"
	pb "awesomeProject2/proto"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc"
)

// Константы времени жизни токенов
const (
	DefaultAccessTokenExpiry  = 15 * time.Minute   // Access токен живет 15 минут
	DefaultRefreshTokenExpiry = 7 * 24 * time.Hour // Refresh токен живет 7 дней
)

// Config хранит конфигурацию приложения
type Config struct {
	DBHost             string
	DBPort             string
	DBUser             string
	DBPassword         string
	DBName             string
	JWTSecret          string
	AccessTokenExpiry  time.Duration
	RefreshTokenExpiry time.Duration
	ServerPort         string
}

// AuthServer - структура нашего gRPC сервера авторизации
// Теперь использует репозитории для работы с БД
type AuthServer struct {
	pb.UnimplementedAuthServiceServer
	userRepo           *database.UserRepository  // Репозиторий для работы с пользователями
	tokenRepo          *database.TokenRepository // Репозиторий для работы с токенами
	jwtSecret          []byte                    // Секретный ключ для подписи JWT токенов
	accessTokenExpiry  time.Duration             // Время жизни access токена
	refreshTokenExpiry time.Duration             // Время жизни refresh токена
}

// JWTClaims - структура для хранения данных в JWT токене
type JWTClaims struct {
	UserID   int64  `json:"user_id"`  // ID пользователя
	Username string `json:"username"` // Имя пользователя
	jwt.RegisteredClaims
}

// LoadConfig загружает конфигурацию из переменных окружения
func LoadConfig() *Config {
	return &Config{
		DBHost:             getEnv("DB_HOST", "localhost"),
		DBPort:             getEnv("DB_PORT", "5432"),
		DBUser:             getEnv("DB_USER", "authuser"),
		DBPassword:         getEnv("DB_PASSWORD", "authpassword"),
		DBName:             getEnv("DB_NAME", "authdb"),
		JWTSecret:          getEnv("JWT_SECRET", "my-super-secret-key-change-in-production"),
		AccessTokenExpiry:  parseDuration(getEnv("ACCESS_TOKEN_EXPIRY", "15m"), DefaultAccessTokenExpiry),
		RefreshTokenExpiry: parseDuration(getEnv("REFRESH_TOKEN_EXPIRY", "168h"), DefaultRefreshTokenExpiry),
		ServerPort:         getEnv("SERVER_PORT", "50051"),
	}
}

// getEnv получает переменную окружения или возвращает значение по умолчанию
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// parseDuration парсит строку duration или возвращает значение по умолчанию
func parseDuration(s string, defaultDuration time.Duration) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		log.Printf("Ошибка парсинга duration '%s', использую значение по умолчанию: %v", s, defaultDuration)
		return defaultDuration
	}
	return d
}

// NewAuthServer создает новый экземпляр сервера авторизации
func NewAuthServer(userRepo *database.UserRepository, tokenRepo *database.TokenRepository, config *Config) *AuthServer {
	return &AuthServer{
		userRepo:           userRepo,
		tokenRepo:          tokenRepo,
		jwtSecret:          []byte(config.JWTSecret),
		accessTokenExpiry:  config.AccessTokenExpiry,
		refreshTokenExpiry: config.RefreshTokenExpiry,
	}
}

// Register обрабатывает регистрацию нового пользователя
func (s *AuthServer) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.AuthResponse, error) {
	log.Printf("Получен запрос на регистрацию: username=%s, email=%s", req.Username, req.Email)

	// Хешируем пароль с помощью bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("Ошибка хеширования пароля: %v", err)
		return &pb.AuthResponse{
			Success: false,
			Message: "Ошибка при обработке пароля",
		}, nil
	}

	// Создаем пользователя через репозиторий
	user, err := s.userRepo.Create(ctx, req.Username, req.Email, string(hashedPassword))
	if err != nil {
		if err == database.ErrUserAlreadyExists {
			log.Printf("Ошибка регистрации: пользователь уже существует")
			return &pb.AuthResponse{
				Success: false,
				Message: "Пользователь с таким именем или email уже существует",
			}, nil
		}

		log.Printf("Ошибка при создании пользователя: %v", err)
		return &pb.AuthResponse{
			Success: false,
			Message: "Ошибка при регистрации",
		}, nil
	}

	log.Printf("Пользователь успешно зарегистрирован: ID=%d, username=%s", user.ID, user.Username)

	// Генерируем Access и Refresh токены
	accessToken, err := s.generateAccessToken(user)
	if err != nil {
		log.Printf("Ошибка генерации access токена: %v", err)
		return &pb.AuthResponse{
			Success: false,
			Message: "Ошибка при генерации токена",
		}, nil
	}

	refreshToken, err := s.generateRefreshToken(ctx, user)
	if err != nil {
		log.Printf("Ошибка генерации refresh токена: %v", err)
		return &pb.AuthResponse{
			Success: false,
			Message: "Ошибка при генерации токена",
		}, nil
	}

	return &pb.AuthResponse{
		Success:      true,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		Message:      "Регистрация прошла успешно",
		UserId:       user.ID,
		Username:     user.Username,
		ExpiresIn:    int64(s.accessTokenExpiry.Seconds()),
	}, nil
}

// Login обрабатывает вход пользователя
func (s *AuthServer) Login(ctx context.Context, req *pb.LoginRequest) (*pb.AuthResponse, error) {
	log.Printf("Получен запрос на вход: username=%s", req.Username)

	// Ищем пользователя через репозиторий
	user, err := s.userRepo.FindByUsername(ctx, req.Username)
	if err != nil {
		if err == database.ErrUserNotFound {
			log.Printf("Ошибка входа: пользователь %s не найден", req.Username)
			return &pb.AuthResponse{
				Success: false,
				Message: "Неверное имя пользователя или пароль",
			}, nil
		}

		log.Printf("Ошибка при поиске пользователя: %v", err)
		return &pb.AuthResponse{
			Success: false,
			Message: "Ошибка при входе",
		}, nil
	}

	// Проверяем пароль
	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password))
	if err != nil {
		log.Printf("Ошибка входа: неверный пароль для пользователя %s", req.Username)
		return &pb.AuthResponse{
			Success: false,
			Message: "Неверное имя пользователя или пароль",
		}, nil
	}

	log.Printf("Пользователь успешно вошел: ID=%d, username=%s", user.ID, user.Username)

	// Генерируем новые токены
	accessToken, err := s.generateAccessToken(user)
	if err != nil {
		log.Printf("Ошибка генерации access токена: %v", err)
		return &pb.AuthResponse{
			Success: false,
			Message: "Ошибка при генерации токена",
		}, nil
	}

	refreshToken, err := s.generateRefreshToken(ctx, user)
	if err != nil {
		log.Printf("Ошибка генерации refresh токена: %v", err)
		return &pb.AuthResponse{
			Success: false,
			Message: "Ошибка при генерации токена",
		}, nil
	}

	return &pb.AuthResponse{
		Success:      true,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		Message:      "Вход выполнен успешно",
		UserId:       user.ID,
		Username:     user.Username,
		ExpiresIn:    int64(s.accessTokenExpiry.Seconds()),
	}, nil
}

// ValidateToken проверяет валидность JWT токена
func (s *AuthServer) ValidateToken(ctx context.Context, req *pb.ValidateRequest) (*pb.ValidateResponse, error) {
	log.Printf("Получен запрос на проверку токена")

	token, err := jwt.ParseWithClaims(req.Token, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный метод подписи: %v", token.Header["alg"])
		}
		return s.jwtSecret, nil
	})

	if err != nil {
		log.Printf("Ошибка валидации токена: %v", err)
		return &pb.ValidateResponse{
			Valid:   false,
			Message: "Невалидный токен",
		}, nil
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		log.Printf("Ошибка: токен не валиден или неверный формат claims")
		return &pb.ValidateResponse{
			Valid:   false,
			Message: "Невалидный токен",
		}, nil
	}

	log.Printf("Токен валиден для пользователя: ID=%d, username=%s", claims.UserID, claims.Username)

	return &pb.ValidateResponse{
		Valid:    true,
		UserId:   claims.UserID,
		Username: claims.Username,
		Message:  "Токен валиден",
	}, nil
}

// RefreshToken обновляет access токен с помощью refresh токена
func (s *AuthServer) RefreshToken(ctx context.Context, req *pb.RefreshRequest) (*pb.RefreshResponse, error) {
	log.Printf("Получен запрос на обновление токена")

	// Ищем refresh токен через репозиторий
	tokenData, user, err := s.tokenRepo.FindByToken(ctx, req.RefreshToken)
	if err != nil {
		if err == database.ErrTokenNotFound {
			log.Printf("Ошибка: refresh токен не найден в базе данных")
			return &pb.RefreshResponse{
				Success: false,
				Message: "Невалидный refresh токен",
			}, nil
		}

		log.Printf("Ошибка при поиске refresh токена: %v", err)
		return &pb.RefreshResponse{
			Success: false,
			Message: "Ошибка при обновлении токена",
		}, nil
	}

	// Проверяем, не отозван ли токен
	if tokenData.Revoked {
		log.Printf("Ошибка: refresh токен был отозван")
		return &pb.RefreshResponse{
			Success: false,
			Message: "Токен был отозван. Пожалуйста, войдите заново",
		}, nil
	}

	// Проверяем, не истек ли refresh токен
	if time.Now().After(tokenData.ExpiresAt) {
		log.Printf("Ошибка: refresh токен истек")
		// Удаляем истекший токен
		s.tokenRepo.Delete(ctx, req.RefreshToken)
		return &pb.RefreshResponse{
			Success: false,
			Message: "Refresh токен истек. Пожалуйста, войдите заново",
		}, nil
	}

	log.Printf("Обновление токенов для пользователя: ID=%d, username=%s", user.ID, user.Username)

	// Генерируем новый access токен
	newAccessToken, err := s.generateAccessToken(user)
	if err != nil {
		log.Printf("Ошибка генерации нового access токена: %v", err)
		return &pb.RefreshResponse{
			Success: false,
			Message: "Ошибка при генерации токена",
		}, nil
	}

	// REFRESH TOKEN ROTATION
	// Удаляем старый refresh токен
	err = s.tokenRepo.Delete(ctx, req.RefreshToken)
	if err != nil {
		log.Printf("Ошибка при удалении старого refresh токена: %v", err)
	}

	// Создаем новый refresh токен
	newRefreshToken, err := s.generateRefreshToken(ctx, user)
	if err != nil {
		log.Printf("Ошибка генерации нового refresh токена: %v", err)
		return &pb.RefreshResponse{
			Success: false,
			Message: "Ошибка при генерации токена",
		}, nil
	}

	log.Printf("Токены успешно обновлены для пользователя %s", user.Username)

	return &pb.RefreshResponse{
		Success:      true,
		AccessToken:  newAccessToken,
		RefreshToken: newRefreshToken,
		Message:      "Токены успешно обновлены",
		ExpiresIn:    int64(s.accessTokenExpiry.Seconds()),
	}, nil
}

// GetProfile - ЗАЩИЩЕННЫЙ метод для получения профиля пользователя
func (s *AuthServer) GetProfile(ctx context.Context, req *pb.GetProfileRequest) (*pb.GetProfileResponse, error) {
	log.Printf("Получен запрос на получение профиля")

	if req.AccessToken == "" {
		log.Printf("Ошибка: access токен не предоставлен")
		return &pb.GetProfileResponse{
			Success: false,
			Message: "Access токен обязателен. Пожалуйста, авторизуйтесь",
		}, nil
	}

	// Извлекаем пользователя из токена
	user, err := s.extractUserFromToken(ctx, req.AccessToken)
	if err != nil {
		log.Printf("Ошибка извлечения пользователя из токена: %v", err)
		return &pb.GetProfileResponse{
			Success: false,
			Message: fmt.Sprintf("Невалидный токен: %v", err),
		}, nil
	}

	log.Printf("✅ Доступ разрешен для пользователя: ID=%d, username=%s", user.ID, user.Username)

	return &pb.GetProfileResponse{
		Success:   true,
		UserId:    user.ID,
		Username:  user.Username,
		Email:     user.Email,
		CreatedAt: user.CreatedAt.Format(time.RFC3339),
		Message:   "Профиль успешно получен",
	}, nil
}

// extractUserFromToken извлекает и валидирует пользователя из access токена
func (s *AuthServer) extractUserFromToken(ctx context.Context, tokenString string) (*database.User, error) {
	// Парсим токен
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("неожиданный метод подписи: %v", token.Header["alg"])
		}
		return s.jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("ошибка парсинга токена: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("невалидный токен или неверный формат claims")
	}

	// Проверяем, что это access токен
	if claims.Subject != "access" {
		return nil, fmt.Errorf("ожидался access токен, получен: %s", claims.Subject)
	}

	// Ищем пользователя через репозиторий
	user, err := s.userRepo.FindByID(ctx, claims.UserID)
	if err != nil {
		if err == database.ErrUserNotFound {
			return nil, fmt.Errorf("пользователь с ID %d не найден", claims.UserID)
		}
		return nil, fmt.Errorf("ошибка при поиске пользователя: %w", err)
	}

	return user, nil
}

// generateAccessToken создает новый ACCESS JWT токен
func (s *AuthServer) generateAccessToken(user *database.User) (string, error) {
	claims := JWTClaims{
		UserID:   user.ID,
		Username: user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(s.accessTokenExpiry)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "auth-service",
			Subject:   "access",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", err
	}

	log.Printf("Создан новый access токен для пользователя %s (истекает через %v)", user.Username, s.accessTokenExpiry)
	return tokenString, nil
}

// generateRefreshToken создает новый REFRESH токен и сохраняет через репозиторий
func (s *AuthServer) generateRefreshToken(ctx context.Context, user *database.User) (string, error) {
	// Генерируем случайную строку
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	token := hex.EncodeToString(bytes)

	// Сохраняем через репозиторий
	expiresAt := time.Now().Add(s.refreshTokenExpiry)
	_, err := s.tokenRepo.Create(ctx, token, user.ID, expiresAt)
	if err != nil {
		return "", fmt.Errorf("ошибка сохранения refresh токена: %w", err)
	}

	log.Printf("Создан новый refresh токен для пользователя %s (истекает через %v)", user.Username, s.refreshTokenExpiry)
	return token, nil
}

func main() {
	// Загружаем конфигурацию
	config := LoadConfig()

	log.Println("🔧 Конфигурация загружена:")
	log.Printf("   DB: %s@%s:%s/%s", config.DBUser, config.DBHost, config.DBPort, config.DBName)
	log.Printf("   Access Token: %v", config.AccessTokenExpiry)
	log.Printf("   Refresh Token: %v", config.RefreshTokenExpiry)

	// Подключаемся к PostgreSQL
	dbConfig := &database.Config{
		Host:     config.DBHost,
		Port:     config.DBPort,
		User:     config.DBUser,
		Password: config.DBPassword,
		DBName:   config.DBName,
	}

	db, err := database.Connect(dbConfig)
	if err != nil {
		log.Fatalf("❌ Ошибка подключения к БД: %v", err)
	}
	defer db.Close()

	// Создаем репозитории
	userRepo := database.NewUserRepository(db)
	tokenRepo := database.NewTokenRepository(db)

	// Создаем TCP listener
	listener, err := net.Listen("tcp", ":"+config.ServerPort)
	if err != nil {
		log.Fatalf("❌ Не удалось создать listener: %v", err)
	}

	// Создаем gRPC сервер
	grpcServer := grpc.NewServer()

	// Создаем экземпляр auth сервера с репозиториями
	authServer := NewAuthServer(userRepo, tokenRepo, config)

	// Регистрируем сервис
	pb.RegisterAuthServiceServer(grpcServer, authServer)

	log.Printf("🚀 gRPC сервер авторизации запущен на порту %s", config.ServerPort)
	log.Printf("⏱️  Access токен: %v", config.AccessTokenExpiry)
	log.Printf("⏱️  Refresh токен: %v", config.RefreshTokenExpiry)
	log.Println("✅ Подключено к PostgreSQL")
	log.Println("📦 Используются репозитории для работы с БД")
	log.Println("📡 Ожидание подключений...")

	// Запускаем сервер
	if err := grpcServer.Serve(listener); err != nil {
		log.Fatalf("❌ Ошибка при запуске сервера: %v", err)
	}
}
