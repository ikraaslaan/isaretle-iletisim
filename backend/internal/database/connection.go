package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect PostgreSQL (Supabase) veritabanına bağlantı havuzu açar ve test eder
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	// Bağlantı havuzu ayarlarını yapılandır
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("veritabanı bağlantı adresi ayrıştırılamadı: %w", err)
	}

	// Havuz limitleri
	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 1 * time.Hour
	cfg.MaxConnIdleTime = 15 * time.Minute

	// Havuzu oluştur
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("bağlantı havuzu oluşturulamadı: %w", err)
	}

	// Bağlantıyı test et (Ping)
	pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("veritabanına erişilemedi (ping hatası): %w", err)
	}

	return pool, nil
}
