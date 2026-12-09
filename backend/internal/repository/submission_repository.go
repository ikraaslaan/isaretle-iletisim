package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"isaretle-iletisim/backend/internal/models"
)

// SubmissionRepository fotoğraf yüklemelerinin veritabanı işlemlerini yönetir
type SubmissionRepository struct {
	pool *pgxpool.Pool
}

// NewSubmissionRepository yeni bir SubmissionRepository örneği oluşturur
func NewSubmissionRepository(pool *pgxpool.Pool) *SubmissionRepository {
	return &SubmissionRepository{pool: pool}
}

// CreateSubmission yeni fotoğraf yükleme kaydı oluşturur (geriye uyumluluk)
func (r *SubmissionRepository) CreateSubmission(ctx context.Context, sub *models.Submission) error {
	return r.CreateSubmissionInBatch(ctx, sub, "")
}

// CreateSubmissionInBatch fotoğrafı belirtilen pakete bağlı olarak oluşturur
func (r *SubmissionRepository) CreateSubmissionInBatch(ctx context.Context, sub *models.Submission, batchID string) error {
	var aiJSON []byte
	if sub.AIValidationResult != nil {
		aiJSON, _ = json.Marshal(sub.AIValidationResult)
	}

	hand := strings.TrimSpace(sub.DominantHand)
	if hand != "left" && hand != "both" {
		hand = "right"
	}
	sub.DominantHand = hand

	mediaType := strings.TrimSpace(sub.MediaType)
	if mediaType != models.MediaTypeVideo {
		mediaType = models.MediaTypeImage
	}
	sub.MediaType = mediaType

	var query string
	var args []interface{}

	if batchID != "" {
		query = `
	INSERT INTO submissions (user_id, sign_label, dominant_hand, media_type, image_url, thumbnail_url, duration_ms, status, ai_validation_result, batch_id)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	RETURNING id, created_at, COALESCE(updated_at, created_at);
	`
		args = []interface{}{sub.UserID, sub.SignLabel, sub.DominantHand, sub.MediaType, sub.ImageURL, sub.ThumbnailURL, sub.DurationMs, sub.Status, aiJSON, batchID}
		sub.BatchID = &batchID
	} else {
		query = `
	INSERT INTO submissions (user_id, sign_label, dominant_hand, media_type, image_url, thumbnail_url, duration_ms, status, ai_validation_result)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	RETURNING id, created_at, COALESCE(updated_at, created_at);
	`
		args = []interface{}{sub.UserID, sub.SignLabel, sub.DominantHand, sub.MediaType, sub.ImageURL, sub.ThumbnailURL, sub.DurationMs, sub.Status, aiJSON}
	}

	return r.pool.QueryRow(ctx, query, args...).Scan(&sub.ID, &sub.CreatedAt, &sub.UpdatedAt)
}

// CheckSignLabelAvailability seçilen etiketin pasif olup olmadığını veya kotasının dolup dolmadığını kontrol eder
func (r *SubmissionRepository) CheckSignLabelAvailability(ctx context.Context, signLabel string) error {
	query := `
	SELECT 
		COALESCE(ss.is_disabled, false) AS is_disabled,
		COALESCE(ss.target_quota, (SELECT COALESCE(default_sign_quota, 1000) FROM system_settings WHERE id = 1), 1000) AS quota,
		(SELECT COUNT(*) FROM submissions s WHERE UPPER(s.sign_label) = UPPER($1) AND s.status = 'approved') AS approved_count
	FROM (SELECT 1) dummy
	LEFT JOIN sign_settings ss ON UPPER(ss.sign_label) = UPPER($1);
	`
	var isDisabled bool
	var quota int
	var approvedCount int
	if err := r.pool.QueryRow(ctx, query, strings.TrimSpace(signLabel)).Scan(&isDisabled, &quota, &approvedCount); err != nil {
		return nil // Hata durumunda yüklemeyi engelleme
	}
	if isDisabled {
		return errors.New("bu işaret etiketi yönetici tarafından pasife alınmıştır, lütfen başka bir kelime seçiniz")
	}
	if quota > 0 && approvedCount >= quota {
		return fmt.Errorf("'%s' kelimesi için belirlenen %d adetlik veri kotası dolmuştur, lütfen başka bir kelime seçiniz", signLabel, quota)
	}
	return nil
}

// GetDictionaryMetaForContributor katılımcı arayüzü için acil veri bekleyen ve kotası dolmuş/pasif etiketleri döner
func (r *SubmissionRepository) GetDictionaryMetaForContributor(ctx context.Context) ([]models.SignTaskItem, []string, int, error) {
	var defaultQuota int = 1000
	_ = r.pool.QueryRow(ctx, `SELECT COALESCE(default_sign_quota, 1000) FROM system_settings WHERE id = 1;`).Scan(&defaultQuota)

	// 1. Acil (urgent) ve aktif olan kelimeler
	urgentRows, err := r.pool.Query(ctx, `
		SELECT 
			ss.sign_label,
			COALESCE(ss.target_quota, $1) AS target_quota,
			COUNT(s.id) FILTER (WHERE s.status = 'approved') AS approved_count,
			COUNT(s.id) FILTER (WHERE s.status = 'pending') AS pending_count
		FROM sign_settings ss
		LEFT JOIN submissions s ON UPPER(s.sign_label) = UPPER(ss.sign_label)
		WHERE ss.is_urgent = true AND ss.is_disabled = false
		GROUP BY ss.sign_label, ss.target_quota, ss.updated_at
		HAVING COUNT(s.id) FILTER (WHERE s.status = 'approved') < COALESCE(ss.target_quota, $1)
		ORDER BY approved_count ASC, ss.updated_at DESC
		LIMIT 20;
	`, defaultQuota)
	var urgentList []models.SignTaskItem
	if err == nil {
		defer urgentRows.Close()
		for urgentRows.Next() {
			var item models.SignTaskItem
			if err := urgentRows.Scan(&item.SignLabel, &item.TargetQuota, &item.ApprovedCount, &item.PendingCount); err == nil {
				item.IsUrgent = true
				if item.TargetQuota > 0 {
					item.ProgressPct = float64(item.ApprovedCount) * 100.0 / float64(item.TargetQuota)
				}
				urgentList = append(urgentList, item)
			}
		}
	}
	if urgentList == nil {
		urgentList = []models.SignTaskItem{}
	}

	// 2. Pasife alınan veya kotası dolan kelimeler
	disabledRows, err := r.pool.Query(ctx, `
		WITH counts AS (
			SELECT UPPER(sign_label) AS lbl, COUNT(*) AS app_cnt
			FROM submissions
			WHERE status = 'approved'
			GROUP BY UPPER(sign_label)
		)
		SELECT ss.sign_label
		FROM sign_settings ss
		LEFT JOIN counts c ON c.lbl = UPPER(ss.sign_label)
		WHERE ss.is_disabled = true OR COALESCE(c.app_cnt, 0) >= COALESCE(ss.target_quota, $1)
		UNION
		SELECT c.lbl
		FROM counts c
		WHERE c.app_cnt >= $1
		  AND NOT EXISTS (
		      SELECT 1 FROM sign_settings ss2
		      WHERE UPPER(ss2.sign_label) = c.lbl
		  );
	`, defaultQuota)
	var disabledWords []string
	if err == nil {
		defer disabledRows.Close()
		for disabledRows.Next() {
			var w string
			if err := disabledRows.Scan(&w); err == nil && w != "" {
				disabledWords = append(disabledWords, w)
			}
		}
	}
	if disabledWords == nil {
		disabledWords = []string{}
	}

	return urgentList, disabledWords, defaultQuota, nil
}

// GetSubmissionsByUserID kullanıcının yüklediği fotoğraf ve videoları listeler
func (r *SubmissionRepository) GetSubmissionsByUserID(ctx context.Context, userID string) ([]models.Submission, error) {
	query := `
	SELECT id, user_id, batch_id::text, COALESCE(sign_label, ''), COALESCE(dominant_hand, 'right'), COALESCE(media_type, 'image'), image_url, thumbnail_url, COALESCE(duration_ms, 0), status::text, rejection_reason, ai_validation_result, created_at, COALESCE(updated_at, created_at), referee_id, referee_decision, referee_note
	FROM submissions
	WHERE user_id = $1
	ORDER BY created_at DESC;
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("kullanıcı yüklemeleri getirilemedi: %w", err)
	}
	defer rows.Close()

	var list []models.Submission
	for rows.Next() {
		var s models.Submission
		var statusStr string
		var aiJSON []byte
		if err := rows.Scan(
			&s.ID,
			&s.UserID,
			&s.BatchID,
			&s.SignLabel,
			&s.DominantHand,
			&s.MediaType,
			&s.ImageURL,
			&s.ThumbnailURL,
			&s.DurationMs,
			&statusStr,
			&s.RejectionReason,
			&aiJSON,
			&s.CreatedAt,
			&s.UpdatedAt,
			&s.RefereeID,
			&s.RefereeDecision,
			&s.RefereeNote,
		); err != nil {
			return nil, fmt.Errorf("yükleme kaydı okunamadı: %w", err)
		}
		s.Status = models.SubmissionStatus(statusStr)
		if len(aiJSON) > 0 {
			var aiRes models.AIValidationResult
			if err := json.Unmarshal(aiJSON, &aiRes); err == nil {
				s.AIValidationResult = &aiRes
			}
		}
		list = append(list, s)
	}

	return list, rows.Err()
}

// GetUserStats kullanıcının yükleme istatistiklerini ve kredi puanını hesaplar
func (r *SubmissionRepository) GetUserStats(ctx context.Context, userID string) (*models.UserStatsResponse, error) {
	query := `
	SELECT 
		COUNT(s.id) AS total,
		COUNT(s.id) FILTER (WHERE s.status::text = 'approved') AS approved,
		COUNT(s.id) FILTER (WHERE s.status::text IN ('draft', 'ai_pending', 'pending', 'pending_ai', 'pending_review')) AS pending,
		COUNT(s.id) FILTER (WHERE s.status::text IN ('rejected', 'feedback', 'irrelevant')) AS rejected,
		COALESCE(u.reputation_score, 50.00),
		COALESCE(u.blacklist_status, 'none')
	FROM users u
	LEFT JOIN submissions s ON s.user_id = u.id
	WHERE u.id = $1
	GROUP BY u.id, u.reputation_score, u.blacklist_status;
	`

	stats := &models.UserStatsResponse{}
	err := r.pool.QueryRow(ctx, query, userID).Scan(
		&stats.TotalSubmissions,
		&stats.ApprovedCount,
		&stats.PendingCount,
		&stats.RejectedCount,
		&stats.ReputationScore,
		&stats.BlacklistStatus,
	)
	if err != nil {
		return nil, fmt.Errorf("kullanıcı istatistikleri alınamadı: %w", err)
	}

	return stats, nil
}

// UpdateAIValidationResult yüklemenin yapay zeka analiz sonucunu günceller
func (r *SubmissionRepository) UpdateAIValidationResult(ctx context.Context, id string, aiResult *models.AIValidationResult) error {
	var aiJSON []byte
	if aiResult != nil {
		aiJSON, _ = json.Marshal(aiResult)
	}

	query := `
	UPDATE submissions
	SET ai_validation_result = $2, updated_at = NOW()
	WHERE id = $1;
	`
	_, err := r.pool.Exec(ctx, query, id, aiJSON)
	return err
}

// GetSubmissionByID tek bir gönderiyi ID ile getirir
func (r *SubmissionRepository) GetSubmissionByID(ctx context.Context, id string) (*models.Submission, error) {
	query := `
	SELECT id, user_id, batch_id::text, COALESCE(sign_label, ''), COALESCE(dominant_hand, 'right'), COALESCE(media_type, 'image'), image_url, thumbnail_url, COALESCE(duration_ms, 0), status::text, rejection_reason, ai_validation_result, created_at, COALESCE(updated_at, created_at), referee_id, referee_decision, referee_note
	FROM submissions
	WHERE id = $1;
	`
	var s models.Submission
	var statusStr string
	var aiJSON []byte
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&s.ID,
		&s.UserID,
		&s.BatchID,
		&s.SignLabel,
		&s.DominantHand,
		&s.MediaType,
		&s.ImageURL,
		&s.ThumbnailURL,
		&s.DurationMs,
		&statusStr,
		&s.RejectionReason,
		&aiJSON,
		&s.CreatedAt,
		&s.UpdatedAt,
		&s.RefereeID,
		&s.RefereeDecision,
		&s.RefereeNote,
	)
	if err != nil {
		return nil, fmt.Errorf("gönderi bulunamadı: %w", err)
	}
	s.Status = models.SubmissionStatus(statusStr)
	if len(aiJSON) > 0 {
		var aiRes models.AIValidationResult
		if err := json.Unmarshal(aiJSON, &aiRes); err == nil {
			s.AIValidationResult = &aiRes
		}
	}
	return &s, nil
}

// DeleteSubmission gönderiyi veritabanından siler
func (r *SubmissionRepository) DeleteSubmission(ctx context.Context, id string) error {
	query := `DELETE FROM submissions WHERE id = $1;`
	_, err := r.pool.Exec(ctx, query, id)
	return err
}
