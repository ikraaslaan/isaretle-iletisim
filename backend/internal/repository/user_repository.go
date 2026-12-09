package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"isaretle-iletisim/backend/internal/models"
)

// UserRepository veritabanı kullanıcı işlemlerini yönetir
type UserRepository struct {
	pool *pgxpool.Pool
}

// NewUserRepository yeni bir UserRepository örneği oluşturur
func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

// EmailExists verilen e-postanın kayıtlı olup olmadığını kontrol eder
func (r *UserRepository) EmailExists(ctx context.Context, email string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM users WHERE LOWER(email) = LOWER($1));`
	var exists bool
	err := r.pool.QueryRow(ctx, query, strings.TrimSpace(email)).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("e-posta kontrolü hatası: %w", err)
	}
	return exists, nil
}

// CreateUser yeni kullanıcıyı veritabanına ekler ve üretilen alanları doldurur
func (r *UserRepository) CreateUser(ctx context.Context, user *models.User) error {
	query := `
	INSERT INTO users (email, password_hash, full_name, role, is_active)
	VALUES (LOWER($1), $2, $3, $4, $5)
	RETURNING id, created_at, updated_at;
	`

	err := r.pool.QueryRow(
		ctx,
		query,
		user.Email,
		user.PasswordHash,
		user.FullName,
		user.Role,
		user.IsActive,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)

	if err != nil {
		return fmt.Errorf("kullanıcı oluşturulamadı: %w", err)
	}

	return nil
}

// GetUserByEmail e-posta adresine göre kullanıcıyı bulur
func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	query := `
	SELECT id, email, password_hash, full_name, role, is_active,
	       COALESCE(reputation_score, 50.00), COALESCE(blacklist_status, 'none'),
	       blacklisted_reason, assigned_referee_id::text, created_at, updated_at
	FROM users
	WHERE LOWER(email) = LOWER($1);
	`

	user := &models.User{}
	err := r.pool.QueryRow(ctx, query, strings.TrimSpace(email)).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.FullName,
		&user.Role,
		&user.IsActive,
		&user.ReputationScore,
		&user.BlacklistStatus,
		&user.BlacklistedReason,
		&user.AssignedRefereeID,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil // Kullanıcı bulunamadı
		}
		return nil, fmt.Errorf("kullanıcı sorgulama hatası: %w", err)
	}

	return user, nil
}

// GetUserByID kullanıcı kimliğine (ID) göre kullanıcıyı bulur
func (r *UserRepository) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	query := `
	SELECT id, email, password_hash, full_name, role, is_active,
	       COALESCE(reputation_score, 50.00), COALESCE(blacklist_status, 'none'),
	       blacklisted_reason, assigned_referee_id::text, created_at, updated_at
	FROM users
	WHERE id = $1;
	`

	user := &models.User{}
	err := r.pool.QueryRow(ctx, query, strings.TrimSpace(id)).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.FullName,
		&user.Role,
		&user.IsActive,
		&user.ReputationScore,
		&user.BlacklistStatus,
		&user.BlacklistedReason,
		&user.AssignedRefereeID,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil // Kullanıcı bulunamadı
		}
		return nil, fmt.Errorf("ID ile kullanıcı sorgulama hatası: %w", err)
	}

	return user, nil
}

// GetUserAccessState kimlik doğrulama ara yazılımı için kullanıcının güncel aktiflik, ban ve rol durumunu döner
func (r *UserRepository) GetUserAccessState(ctx context.Context, id string) (bool, string, models.UserRole, error) {
	query := `
	SELECT is_active, COALESCE(blacklist_status, 'none'), role
	FROM users
	WHERE id = $1;
	`

	var isActive bool
	var blacklistStatus string
	var role models.UserRole
	err := r.pool.QueryRow(ctx, query, strings.TrimSpace(id)).Scan(&isActive, &blacklistStatus, &role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, "", "", nil
		}
		return false, "", "", fmt.Errorf("kullanıcı erişim durumu sorgulanamadı: %w", err)
	}

	return isActive, blacklistStatus, role, nil
}
func (r *UserRepository) GetUsersByRole(ctx context.Context, role models.UserRole) ([]models.User, error) {
	query := `
	SELECT id, email, password_hash, full_name, role, is_active,
	       COALESCE(reputation_score, 50.00), COALESCE(blacklist_status, 'none'),
	       blacklisted_reason, assigned_referee_id::text, created_at, updated_at
	FROM users
	WHERE role = $1
	ORDER BY created_at DESC;
	`

	rows, err := r.pool.Query(ctx, query, role)
	if err != nil {
		return nil, fmt.Errorf("role göre kullanıcılar listelenemedi: %w", err)
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		var u models.User
		err := rows.Scan(
			&u.ID,
			&u.Email,
			&u.PasswordHash,
			&u.FullName,
			&u.Role,
			&u.IsActive,
			&u.ReputationScore,
			&u.BlacklistStatus,
			&u.BlacklistedReason,
			&u.AssignedRefereeID,
			&u.CreatedAt,
			&u.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("kullanıcı kaydı okunamadı: %w", err)
		}
		users = append(users, u)
	}

	return users, rows.Err()
}
