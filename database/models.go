package database

import "time"

// User представляет пользователя в системе
type User struct {
	ID        int64     `db:"id"`            // Уникальный идентификатор пользователя
	Username  string    `db:"username"`      // Имя пользователя (логин)
	Email     string    `db:"email"`         // Email пользователя
	Password  string    `db:"password_hash"` // Хешированный пароль (bcrypt)
	CreatedAt time.Time `db:"created_at"`    // Когда пользователь был зарегистрирован
	UpdatedAt time.Time `db:"updated_at"`    // Последнее обновление профиля
}

// RefreshToken представляет refresh токен в системе
type RefreshToken struct {
	ID         int64      `db:"id"`           // ID записи в БД
	Token      string     `db:"token"`        // Сам refresh токен
	UserID     int64      `db:"user_id"`      // ID пользователя, которому принадлежит токен
	ExpiresAt  time.Time  `db:"expires_at"`   // Когда токен истекает
	CreatedAt  time.Time  `db:"created_at"`   // Когда токен был создан
	LastUsedAt *time.Time `db:"last_used_at"` // Когда токен последний раз использовался
	Revoked    bool       `db:"revoked"`      // Отозван ли токен (для мгновенного завершения сессии)
	RevokedAt  *time.Time `db:"revoked_at"`   // Когда токен был отозван
}
