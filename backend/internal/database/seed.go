package database

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
	"isaretle-iletisim/backend/internal/security"
)

// adminSeed tohumlanacak yönetici bilgilerini tutar
type adminSeed struct {
	Email    string
	Password string
	FullName string
}

// SeedAdmins sistemdeki sabit 3 yönetici hesabını veritabanına ekler
func SeedAdmins(ctx context.Context, pool *pgxpool.Pool) error {
	admins := []adminSeed{
		{Email: "admin1@isaretle.org", Password: "AdminPassword123!", FullName: "Baş Sistem Yöneticisi"},
		{Email: "admin2@isaretle.org", Password: "AdminPassword123!", FullName: "Yönetici 2"},
		{Email: "admin3@isaretle.org", Password: "AdminPassword123!", FullName: "Yönetici 3"},
	}

	query := `
	INSERT INTO users (email, password_hash, full_name, role, is_active)
	VALUES ($1, $2, $3, 'admin', TRUE)
	ON CONFLICT (email) DO NOTHING;
	`

	for _, admin := range admins {
		hashed, err := security.HashPassword(admin.Password)
		if err != nil {
			return fmt.Errorf("admin şifresi hash'lenemedi (%s): %w", admin.Email, err)
		}

		_, err = pool.Exec(ctx, query, admin.Email, hashed, admin.FullName)
		if err != nil {
			return fmt.Errorf("admin eklenemedi (%s): %w", admin.Email, err)
		}
	}

	log.Println("✅ Sabit yönetici (admin) hesapları kontrol edildi ve doğrulandı.")
	return nil
}
