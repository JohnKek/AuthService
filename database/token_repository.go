package database

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// TokenRepository отвечает за все операции с refresh токенами в БД
type TokenRepository struct {
	db *sql.DB
}

// NewTokenRepository создает новый экземпляр TokenRepository
func NewTokenRepository(db *sql.DB) *TokenRepository {
	return &TokenRepository{db: db}
}

// Create создает новый refresh токен в базе данных
func (r *TokenRepository) Create(ctx context.Context, token string, userID int64, expiresAt time.Time) (*RefreshToken, error) {
	query := `
		INSERT INTO refresh_tokens (token, user_id, expires_at)
		VALUES ($1, $2, $3)
		RETURNING id, token, user_id, expires_at, created_at, last_used_at, revoked, revoked_at
	`

	var rt RefreshToken
	err := r.db.QueryRowContext(ctx, query, token, userID, expiresAt).Scan(
		&rt.ID,
		&rt.Token,
		&rt.UserID,
		&rt.ExpiresAt,
		&rt.CreatedAt,
		&rt.LastUsedAt,
		&rt.Revoked,
		&rt.RevokedAt,
	)

	if err != nil {
		return nil, err
	}

	return &rt, nil
}

// FindByToken ищет refresh токен по его значению
// Также возвращает связанного пользователя
func (r *TokenRepository) FindByToken(ctx context.Context, token string) (*RefreshToken, *User, error) {
	query := `
		SELECT
			rt.id, rt.token, rt.user_id, rt.expires_at, rt.created_at,
			rt.last_used_at, rt.revoked, rt.revoked_at,
			u.id, u.username, u.email, u.password_hash, u.created_at, u.updated_at
		FROM refresh_tokens rt
		JOIN users u ON rt.user_id = u.id
		WHERE rt.token = $1
	`

	var rt RefreshToken
	var user User

	err := r.db.QueryRowContext(ctx, query, token).Scan(
		&rt.ID, &rt.Token, &rt.UserID, &rt.ExpiresAt, &rt.CreatedAt,
		&rt.LastUsedAt, &rt.Revoked, &rt.RevokedAt,
		&user.ID, &user.Username, &user.Email, &user.Password,
		&user.CreatedAt, &user.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil, ErrTokenNotFound
	}
	if err != nil {
		return nil, nil, err
	}

	return &rt, &user, nil
}

// FindByUserID находит все refresh токены пользователя
func (r *TokenRepository) FindByUserID(ctx context.Context, userID int64) ([]*RefreshToken, error) {
	query := `
		SELECT id, token, user_id, expires_at, created_at,
		       last_used_at, revoked, revoked_at
		FROM refresh_tokens
		WHERE user_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []*RefreshToken
	for rows.Next() {
		var rt RefreshToken
		err := rows.Scan(
			&rt.ID, &rt.Token, &rt.UserID, &rt.ExpiresAt, &rt.CreatedAt,
			&rt.LastUsedAt, &rt.Revoked, &rt.RevokedAt,
		)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, &rt)
	}

	return tokens, rows.Err()
}

// Delete удаляет refresh токен из базы данных
func (r *TokenRepository) Delete(ctx context.Context, token string) error {
	query := `DELETE FROM refresh_tokens WHERE token = $1`

	result, err := r.db.ExecContext(ctx, query, token)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrTokenNotFound
	}

	return nil
}

// DeleteByID удаляет refresh токен по ID
func (r *TokenRepository) DeleteByID(ctx context.Context, tokenID int64) error {
	query := `DELETE FROM refresh_tokens WHERE id = $1`

	result, err := r.db.ExecContext(ctx, query, tokenID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrTokenNotFound
	}

	return nil
}

// Revoke отзывает токен (помечает как revoked)
// Используется для мгновенного завершения сессии
func (r *TokenRepository) Revoke(ctx context.Context, token string) error {
	query := `
		UPDATE refresh_tokens
		SET revoked = TRUE, revoked_at = NOW()
		WHERE token = $1
	`

	result, err := r.db.ExecContext(ctx, query, token)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrTokenNotFound
	}

	return nil
}

// RevokeAllUserTokens отзывает все токены пользователя
// Полезно для "выйти со всех устройств"
func (r *TokenRepository) RevokeAllUserTokens(ctx context.Context, userID int64) error {
	query := `
		UPDATE refresh_tokens
		SET revoked = TRUE, revoked_at = NOW()
		WHERE user_id = $1 AND revoked = FALSE
	`

	_, err := r.db.ExecContext(ctx, query, userID)
	return err
}

// UpdateLastUsed обновляет время последнего использования токена
func (r *TokenRepository) UpdateLastUsed(ctx context.Context, token string) error {
	query := `
		UPDATE refresh_tokens
		SET last_used_at = NOW()
		WHERE token = $1
	`

	_, err := r.db.ExecContext(ctx, query, token)
	return err
}

// CleanupExpired удаляет истекшие и отозванные токены
// Можно запускать периодически для очистки БД
func (r *TokenRepository) CleanupExpired(ctx context.Context) (int64, error) {
	query := `
		DELETE FROM refresh_tokens
		WHERE expires_at < NOW() OR revoked = TRUE
	`

	result, err := r.db.ExecContext(ctx, query)
	if err != nil {
		return 0, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}

	return rowsAffected, nil
}

// IsValid проверяет, валиден ли токен (не истек и не отозван)
func (r *TokenRepository) IsValid(ctx context.Context, token string) (bool, error) {
	query := `
		SELECT
			CASE
				WHEN expires_at > NOW() AND revoked = FALSE THEN TRUE
				ELSE FALSE
			END as is_valid
		FROM refresh_tokens
		WHERE token = $1
	`

	var isValid bool
	err := r.db.QueryRowContext(ctx, query, token).Scan(&isValid)

	if err == sql.ErrNoRows {
		return false, ErrTokenNotFound
	}
	if err != nil {
		return false, err
	}

	return isValid, nil
}

// =====================================================
// Ошибки
// =====================================================

var (
	// ErrTokenNotFound возвращается, когда токен не найден
	ErrTokenNotFound = errors.New("токен не найден")

	// ErrTokenExpired возвращается, когда токен истек
	ErrTokenExpired = errors.New("токен истек")

	// ErrTokenRevoked возвращается, когда токен был отозван
	ErrTokenRevoked = errors.New("токен был отозван")
)
