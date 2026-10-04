package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Migrate veritabanında gerekli tabloları otomatik oluşturur
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	query := `
	CREATE TABLE IF NOT EXISTS users (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		email VARCHAR(255) UNIQUE NOT NULL,
		password_hash VARCHAR(255) NOT NULL,
		full_name VARCHAR(150) NOT NULL,
		role VARCHAR(50) NOT NULL DEFAULT 'contributor',
		is_active BOOLEAN NOT NULL DEFAULT TRUE,
		created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);

	DO $$
	BEGIN
		IF EXISTS (SELECT 1 FROM pg_type WHERE typname = 'submission_status') THEN
			ALTER TYPE submission_status ADD VALUE IF NOT EXISTS 'pending';
			ALTER TYPE submission_status ADD VALUE IF NOT EXISTS 'feedback';
		END IF;
	END
	$$;

	CREATE TABLE IF NOT EXISTS submissions (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		sign_label VARCHAR(150) NOT NULL,
		image_url TEXT NOT NULL,
		status VARCHAR(50) NOT NULL DEFAULT 'pending',
		rejection_reason TEXT,
		created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	-- Mevcut tablolar için sütun güvenceleri
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS sign_label VARCHAR(150);
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS rejection_reason TEXT;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP;
	ALTER TABLE submissions ALTER COLUMN sign_id DROP NOT NULL;

	CREATE INDEX IF NOT EXISTS idx_submissions_user_id ON submissions(user_id);
	CREATE INDEX IF NOT EXISTS idx_submissions_status ON submissions(status);
	`

	_, err := pool.Exec(ctx, query)
	if err != nil {
		return fmt.Errorf("veritabanı tabloları oluşturulurken hata: %w", err)
	}

	return nil
}
