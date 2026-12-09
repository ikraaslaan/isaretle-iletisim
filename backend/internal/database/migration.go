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
		ai_validation_result JSONB,
		created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	-- Mevcut tablolar için sütun güvenceleri
	ALTER TABLE users ADD COLUMN IF NOT EXISTS reputation_score NUMERIC(6,2) NOT NULL DEFAULT 50.00;
	ALTER TABLE users ADD COLUMN IF NOT EXISTS blacklist_status VARCHAR(50) NOT NULL DEFAULT 'none';
	ALTER TABLE users ADD COLUMN IF NOT EXISTS blacklisted_reason TEXT;
	ALTER TABLE users ADD COLUMN IF NOT EXISTS assigned_referee_id UUID REFERENCES users(id) ON DELETE SET NULL;
	ALTER TABLE users ADD COLUMN IF NOT EXISTS claimed_at TIMESTAMPTZ;

	UPDATE users SET reputation_score = 50.00 WHERE reputation_score IS NULL;
	UPDATE users SET blacklist_status = 'none' WHERE blacklist_status IS NULL;

	DO $$
	BEGIN
		IF EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_name = 'submissions' AND column_name = 'status' AND data_type != 'character varying'
		) THEN
			ALTER TABLE submissions ALTER COLUMN status TYPE VARCHAR(50);
		END IF;
	END
	$$;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS sign_label VARCHAR(150);
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS rejection_reason TEXT;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS ai_validation_result JSONB;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS referee_id UUID REFERENCES users(id) ON DELETE SET NULL;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS referee_decision VARCHAR(50);
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS referee_note TEXT;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS dominant_hand VARCHAR(20) NOT NULL DEFAULT 'right';
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS is_archived BOOLEAN NOT NULL DEFAULT FALSE;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS media_type VARCHAR(20) NOT NULL DEFAULT 'image';
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS thumbnail_url TEXT;
	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS duration_ms INT NOT NULL DEFAULT 0;

	DO $$
	BEGIN
		IF EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_name = 'submissions' AND column_name = 'sign_id'
		) THEN
			ALTER TABLE submissions ALTER COLUMN sign_id DROP NOT NULL;
		END IF;
	END
	$$;

	CREATE TABLE IF NOT EXISTS blacklist_votes (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		referee_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		vote VARCHAR(20) NOT NULL,
		reason TEXT,
		created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(user_id, referee_id)
	);

	-- Gönderi Paketleri Tablosu
	CREATE TABLE IF NOT EXISTS submission_batches (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		batch_number INT NOT NULL DEFAULT 1,
		status VARCHAR(50) NOT NULL DEFAULT 'draft',
		photo_count INT NOT NULL DEFAULT 0,
		max_photos INT NOT NULL DEFAULT 12,
		created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
		submitted_at TIMESTAMPTZ,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	ALTER TABLE submissions ADD COLUMN IF NOT EXISTS batch_id UUID REFERENCES submission_batches(id) ON DELETE CASCADE;

	-- Sistem Ayarları Tablosu (Dinamik Jüri Motoru & Varsayılan Kelime Kotası)
	CREATE TABLE IF NOT EXISTS system_settings (
		id INT PRIMARY KEY DEFAULT 1,
		default_sign_quota INT NOT NULL DEFAULT 1000,
		jury_size INT NOT NULL DEFAULT 3,
		vote_threshold INT NOT NULL DEFAULT 2,
		lock_timeout_hours INT NOT NULL DEFAULT 72,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	INSERT INTO system_settings (id, default_sign_quota, jury_size, vote_threshold, lock_timeout_hours)
	VALUES (1, 1000, 3, 2, 72)
	ON CONFLICT (id) DO NOTHING;

	-- Kelime Kota ve Görev Yönetimi Tablosu
	CREATE TABLE IF NOT EXISTS sign_settings (
		sign_label VARCHAR(150) PRIMARY KEY,
		target_quota INT NOT NULL DEFAULT 1000,
		is_disabled BOOLEAN NOT NULL DEFAULT FALSE,
		is_urgent BOOLEAN NOT NULL DEFAULT FALSE,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	-- KVKK Aydınlatma ve Açık Rıza Onay Kayıtları Tablosu
	CREATE TABLE IF NOT EXISTS user_consents (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		consent_type VARCHAR(60) NOT NULL DEFAULT 'kvkk_biometric_upload',
		consent_version VARCHAR(30) NOT NULL,
		accepted BOOLEAN NOT NULL DEFAULT TRUE,
		ip_address VARCHAR(100),
		user_agent TEXT,
		accepted_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(user_id, consent_type, consent_version)
	);

	CREATE INDEX IF NOT EXISTS idx_users_assigned_referee ON users(assigned_referee_id);
	CREATE INDEX IF NOT EXISTS idx_user_consents_user_id ON user_consents(user_id);
	CREATE INDEX IF NOT EXISTS idx_submissions_user_id ON submissions(user_id);
	CREATE INDEX IF NOT EXISTS idx_submissions_status ON submissions(status);
	CREATE INDEX IF NOT EXISTS idx_submissions_sign_label ON submissions(sign_label);
	CREATE INDEX IF NOT EXISTS idx_submissions_referee ON submissions(referee_id);
	CREATE INDEX IF NOT EXISTS idx_submissions_batch_id ON submissions(batch_id);
	CREATE INDEX IF NOT EXISTS idx_submissions_media_type_status ON submissions(media_type, status);
	CREATE INDEX IF NOT EXISTS idx_submission_batches_user ON submission_batches(user_id);
	CREATE INDEX IF NOT EXISTS idx_blacklist_votes_user ON blacklist_votes(user_id);
	`

	_, err := pool.Exec(ctx, query)
	if err != nil {
		return fmt.Errorf("veritabanı tabloları oluşturulurken hata: %w", err)
	}

	return nil
}
