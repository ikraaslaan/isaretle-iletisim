package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"isaretle-iletisim/backend/internal/models"
)

// ConsentRepository KVKK aydınlatma ve açık rıza onay kayıtlarını yönetir
type ConsentRepository struct {
	pool *pgxpool.Pool
}

// NewConsentRepository yeni bir ConsentRepository örneği oluşturur
func NewConsentRepository(pool *pgxpool.Pool) *ConsentRepository {
	return &ConsentRepository{pool: pool}
}

// HasAcceptedConsent kullanıcının belirtilen rıza türü ve sürümünü onaylayıp onaylamadığını döner
func (r *ConsentRepository) HasAcceptedConsent(ctx context.Context, userID, consentType, version string) (bool, *time.Time, error) {
	query := `
	SELECT accepted_at
	FROM user_consents
	WHERE user_id = $1
	  AND consent_type = $2
	  AND consent_version = $3
	  AND accepted = TRUE
	LIMIT 1;
	`

	var acceptedAt time.Time
	err := r.pool.QueryRow(ctx, query, strings.TrimSpace(userID), consentType, version).Scan(&acceptedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil, nil
		}
		return false, nil, fmt.Errorf("KVKK onay durumu sorgulanamadı: %w", err)
	}

	return true, &acceptedAt, nil
}

// RecordConsent kullanıcının KVKK açık rıza onayını IP ve User-Agent bilgisiyle kalıcı olarak kaydeder
func (r *ConsentRepository) RecordConsent(ctx context.Context, userID, consentType, version, ipAddress, userAgent string) (*models.ConsentRecord, error) {
	if strings.TrimSpace(version) == "" {
		version = models.CurrentKVKKConsentVersion
	}
	if len(ipAddress) > 100 {
		ipAddress = ipAddress[:100]
	}
	if len(userAgent) > 512 {
		userAgent = userAgent[:512]
	}

	insertQuery := `
	INSERT INTO user_consents (user_id, consent_type, consent_version, accepted, ip_address, user_agent, accepted_at)
	VALUES ($1, $2, $3, TRUE, $4, $5, NOW())
	ON CONFLICT (user_id, consent_type, consent_version) DO NOTHING;
	`
	if _, err := r.pool.Exec(ctx, insertQuery, strings.TrimSpace(userID), consentType, version, ipAddress, userAgent); err != nil {
		return nil, fmt.Errorf("KVKK rıza kaydı oluşturulamadı: %w", err)
	}

	selectQuery := `
	SELECT id, user_id, consent_type, consent_version, accepted, COALESCE(ip_address, ''), COALESCE(user_agent, ''), accepted_at
	FROM user_consents
	WHERE user_id = $1
	  AND consent_type = $2
	  AND consent_version = $3;
	`
	var rec models.ConsentRecord
	err := r.pool.QueryRow(ctx, selectQuery, strings.TrimSpace(userID), consentType, version).Scan(
		&rec.ID,
		&rec.UserID,
		&rec.ConsentType,
		&rec.ConsentVersion,
		&rec.Accepted,
		&rec.IPAddress,
		&rec.UserAgent,
		&rec.AcceptedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("KVKK rıza kaydı okunamadı: %w", err)
	}

	return &rec, nil
}
