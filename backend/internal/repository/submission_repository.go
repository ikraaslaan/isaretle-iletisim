package repository

import (
	"context"
	"encoding/json"
	"fmt"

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

	var query string
	var args []interface{}

	if batchID != "" {
		query = `
	INSERT INTO submissions (user_id, sign_label, image_url, status, ai_validation_result, batch_id)
	VALUES ($1, $2, $3, $4, $5, $6)
	RETURNING id, created_at, COALESCE(updated_at, created_at);
	`
		args = []interface{}{sub.UserID, sub.SignLabel, sub.ImageURL, sub.Status, aiJSON, batchID}
		sub.BatchID = &batchID
	} else {
		query = `
	INSERT INTO submissions (user_id, sign_label, image_url, status, ai_validation_result)
	VALUES ($1, $2, $3, $4, $5)
	RETURNING id, created_at, COALESCE(updated_at, created_at);
	`
		args = []interface{}{sub.UserID, sub.SignLabel, sub.ImageURL, sub.Status, aiJSON}
	}

	return r.pool.QueryRow(ctx, query, args...).Scan(&sub.ID, &sub.CreatedAt, &sub.UpdatedAt)
}


// GetSubmissionsByUserID kullanıcının yüklediği fotoğrafları listeler
func (r *SubmissionRepository) GetSubmissionsByUserID(ctx context.Context, userID string) ([]models.Submission, error) {
	query := `
	SELECT id, user_id, batch_id::text, COALESCE(sign_label, ''), image_url, status::text, rejection_reason, ai_validation_result, created_at, COALESCE(updated_at, created_at), referee_id, referee_decision, referee_note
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
			&s.ImageURL,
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
	SELECT id, user_id, batch_id::text, COALESCE(sign_label, ''), image_url, status::text, rejection_reason, ai_validation_result, created_at, COALESCE(updated_at, created_at), referee_id, referee_decision, referee_note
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
		&s.ImageURL,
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
