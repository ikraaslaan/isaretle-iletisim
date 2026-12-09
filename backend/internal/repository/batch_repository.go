package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"isaretle-iletisim/backend/internal/models"
)

// BatchRepository kullanıcı paket işlemlerini yönetir
type BatchRepository struct {
	pool *pgxpool.Pool
}

// NewBatchRepository yeni bir BatchRepository örneği oluşturur
func NewBatchRepository(pool *pgxpool.Pool) *BatchRepository {
	return &BatchRepository{pool: pool}
}

// GetOrCreateDraftBatch kullanıcının aktif paketini getirir.
// Kurallar:
// 1. Mevcut paketin kotası (max_photos) dolmadan yeni paket açılmaz (uzmana gönderilmiş olsa bile yeni fotoğraflar aynı pakete ilave edilir).
// 2. Paket kotası dolduktan sonra da uzman o paketteki tüm fotoğrafları değerlendirmeden yeni paket açılmaz.
// 3. Ancak mevcut paket kotasını doldurmuş VE uzman içindeki tüm fotoğrafları değerlendirmişse yeni paket açılır.
func (r *BatchRepository) GetOrCreateDraftBatch(ctx context.Context, userID string, maxPhotos int) (*models.SubmissionBatch, error) {
	// 0. Kullanıcının aktif ve engellenmemiş olduğunu doğrula
	var isActive bool
	var blacklistStatus string
	if err := r.pool.QueryRow(ctx, `SELECT is_active, COALESCE(blacklist_status, 'none') FROM users WHERE id = $1`, userID).Scan(&isActive, &blacklistStatus); err != nil {
		return nil, fmt.Errorf("kullanıcı doğrulanamadı: %w", err)
	}
	if !isActive || blacklistStatus == "banned" {
		return nil, errors.New("hesabınız askıya alındığı veya engellendiği için işlem yapamazsınız")
	}

	// 1. Henüz tamamlanmamış (kotası dolmamış VEYA uzman tarafından henüz tüm fotoğrafları değerlendirilmemiş) en ilk paketi bul
	activeQuery := `
	SELECT b.id, b.user_id, b.batch_number, b.status,
	       (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id) AS actual_count,
	       (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id AND s.status IN ('draft', 'ai_pending')) AS draft_count,
	       b.max_photos, b.created_at, b.submitted_at, b.updated_at
	FROM submission_batches b
	WHERE b.user_id = $1
	  AND (
	      (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id) < b.max_photos
	      OR (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id AND s.status IN ('draft', 'ai_pending', 'pending')) > 0
	  )
	ORDER BY b.batch_number ASC
	LIMIT 1;
	`
	var b models.SubmissionBatch
	var submittedAt *time.Time
	err := r.pool.QueryRow(ctx, activeQuery, userID).Scan(
		&b.ID, &b.UserID, &b.BatchNumber, &b.Status, &b.PhotoCount, &b.DraftCount,
		&b.MaxPhotos, &b.CreatedAt, &submittedAt, &b.UpdatedAt,
	)
	if err == nil {
		b.SubmittedAt = submittedAt
		// Bu aktif paketten sonra yanlışlıkla oluşmuş boş paket varsa temizle
		_, _ = r.pool.Exec(ctx, `
			DELETE FROM submission_batches
			WHERE user_id = $1
			  AND batch_number > $2
			  AND (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = submission_batches.id) = 0;
		`, userID, b.BatchNumber)
		return &b, nil
	}
	if err != pgx.ErrNoRows {
		return nil, fmt.Errorf("aktif paket sorgulanamadı: %w", err)
	}

	// 2. Buraya gelindiyse ya kullanıcının hiç paketi yoktur ya da mevcut paketlerinin tamamı:
	//    - Kotasını doldurmuş (12/12) VE
	//    - Uzman tarafından tüm fotoğrafları değerlendirilmiş (0 bekleyen) durumdadır.
	//    Bu durumda bir sonraki paketi oluşturabiliriz!
	var lastBatchNum int
	_ = r.pool.QueryRow(ctx, `SELECT COALESCE(MAX(batch_number), 0) FROM submission_batches WHERE user_id = $1`, userID).Scan(&lastBatchNum)

	insertQuery := `
	INSERT INTO submission_batches (user_id, batch_number, status, photo_count, max_photos)
	VALUES ($1, $2, 'draft', 0, $3)
	RETURNING id, user_id, batch_number, status, photo_count, max_photos, created_at, submitted_at, updated_at;
	`
	var newBatch models.SubmissionBatch
	var newSubmittedAt *time.Time
	err = r.pool.QueryRow(ctx, insertQuery, userID, lastBatchNum+1, maxPhotos).Scan(
		&newBatch.ID, &newBatch.UserID, &newBatch.BatchNumber, &newBatch.Status, &newBatch.PhotoCount,
		&newBatch.MaxPhotos, &newBatch.CreatedAt, &newSubmittedAt, &newBatch.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("yeni paket oluşturulamadı: %w", err)
	}
	newBatch.SubmittedAt = newSubmittedAt
	return &newBatch, nil
}

// UpdateBatchPhotoCount paket fotoğraf sayısını günceller
func (r *BatchRepository) UpdateBatchPhotoCount(ctx context.Context, batchID string) error {
	_, err := r.pool.Exec(ctx, `
	UPDATE submission_batches
	SET photo_count = (SELECT COUNT(*) FROM submissions WHERE batch_id = $1),
	    updated_at = NOW()
	WHERE id = $1;
	`, batchID)
	return err
}

// GetBatchWithSubmissions aktif paketi ve içindeki fotoğrafları getirir
func (r *BatchRepository) GetBatchWithSubmissions(ctx context.Context, userID string) (*models.BatchWithSubmissions, error) {
	batch, err := r.GetOrCreateDraftBatch(ctx, userID, 12)
	if err != nil {
		return nil, err
	}

	return r.GetBatchByIDWithSubmissions(ctx, batch.ID, userID)
}

// SubmitBatch paketteki henüz gönderilmemiş (draft/ai_pending) fotoğrafları uzmana gönderir
func (r *BatchRepository) SubmitBatch(ctx context.Context, batchID, userID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Kullanıcının aktif ve engellenmemiş olduğunu doğrula
	var isActive bool
	var blacklistStatus string
	if err := tx.QueryRow(ctx, `SELECT is_active, COALESCE(blacklist_status, 'none') FROM users WHERE id = $1`, userID).Scan(&isActive, &blacklistStatus); err != nil {
		return fmt.Errorf("kullanıcı doğrulanamadı: %w", err)
	}
	if !isActive || blacklistStatus == "banned" {
		return errors.New("hesabınız askıya alındığı veya engellendiği için paket gönderemezsiniz")
	}

	// Paketin bu kullanıcıya ait olduğunu doğrula (daha önce submitted olmuş bir pakete ilave yapılmış olabilir)
	var count int
	err = tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM submission_batches WHERE id = $1 AND user_id = $2`,
		batchID, userID,
	).Scan(&count)
	if err != nil || count == 0 {
		return fmt.Errorf("geçerli paket bulunamadı")
	}

	// Paketteki henüz gönderilmemiş (draft/ai_pending) fotoğraf sayısını kontrol et
	var draftPhotoCount int
	_ = tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM submissions WHERE batch_id = $1 AND status IN ('draft', 'ai_pending')`,
		batchID,
	).Scan(&draftPhotoCount)
	if draftPhotoCount == 0 {
		return fmt.Errorf("pakette uzmana gönderilecek yeni fotoğraf bulunmuyor")
	}

	// Paketteki draft/ai_pending fotoğrafları pending yap
	_, err = tx.Exec(ctx, `
	UPDATE submissions
	SET status = 'pending', updated_at = NOW()
	WHERE batch_id = $1 AND status IN ('draft', 'ai_pending');
	`, batchID)
	if err != nil {
		return fmt.Errorf("fotoğraflar güncellenemedi: %w", err)
	}

	// Batch durumunu submitted yap ve fotoğraf sayısını senkronla
	_, err = tx.Exec(ctx, `
	UPDATE submission_batches
	SET status = 'submitted',
	    photo_count = (SELECT COUNT(*) FROM submissions WHERE batch_id = $1),
	    submitted_at = NOW(),
	    updated_at = NOW()
	WHERE id = $1;
	`, batchID)
	if err != nil {
		return fmt.Errorf("paket durumu güncellenemedi: %w", err)
	}

	return tx.Commit(ctx)
}

// GetBatchByIDWithSubmissions belirli bir paketi ve içindeki fotoğrafları getirir
func (r *BatchRepository) GetBatchByIDWithSubmissions(ctx context.Context, batchID, userID string) (*models.BatchWithSubmissions, error) {
	query := `
	SELECT b.id, b.user_id, b.batch_number, b.status,
	       (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id) AS actual_count,
	       (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id AND s.status IN ('draft', 'ai_pending')) AS draft_count,
	       b.max_photos, b.created_at, b.submitted_at, b.updated_at
	FROM submission_batches b
	WHERE b.id = $1 AND b.user_id = $2;
	`
	var b models.SubmissionBatch
	var submittedAt *time.Time
	err := r.pool.QueryRow(ctx, query, batchID, userID).Scan(
		&b.ID, &b.UserID, &b.BatchNumber, &b.Status, &b.PhotoCount, &b.DraftCount,
		&b.MaxPhotos, &b.CreatedAt, &submittedAt, &b.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("paket bulunamadı: %w", err)
	}
	b.SubmittedAt = submittedAt

	subsQuery := `
	SELECT id, user_id, batch_id::text, COALESCE(sign_label, ''), COALESCE(dominant_hand, 'right'),
	       COALESCE(media_type, 'image'), image_url, thumbnail_url, COALESCE(duration_ms, 0), status::text,
	       rejection_reason, ai_validation_result, created_at, COALESCE(updated_at, created_at),
	       referee_id, referee_decision, referee_note
	FROM submissions
	WHERE batch_id = $1
	ORDER BY created_at ASC;
	`
	rows, err := r.pool.Query(ctx, subsQuery, b.ID)
	if err != nil {
		return nil, fmt.Errorf("paket kayıtları sorgulanamadı: %w", err)
	}
	defer rows.Close()

	var subs []models.Submission
	for rows.Next() {
		var s models.Submission
		var statusStr string
		var aiJSON []byte
		if err := rows.Scan(
			&s.ID, &s.UserID, &s.BatchID, &s.SignLabel, &s.DominantHand,
			&s.MediaType, &s.ImageURL, &s.ThumbnailURL, &s.DurationMs,
			&statusStr, &s.RejectionReason, &aiJSON,
			&s.CreatedAt, &s.UpdatedAt, &s.RefereeID, &s.RefereeDecision, &s.RefereeNote,
		); err != nil {
			return nil, fmt.Errorf("kayıt okunamadı: %w", err)
		}
		s.Status = models.SubmissionStatus(statusStr)
		if len(aiJSON) > 0 {
			var aiRes models.AIValidationResult
			if err := json.Unmarshal(aiJSON, &aiRes); err == nil {
				s.AIValidationResult = &aiRes
			}
		}
		subs = append(subs, s)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return &models.BatchWithSubmissions{
		Batch:       &b,
		Submissions: subs,
	}, nil
}

// GetUserBatches kullanıcının paketlerini listeler.
// Mevcut paketin kotası dolmadan yeni paket oluşturmaz.
func (r *BatchRepository) GetUserBatches(ctx context.Context, userID string) ([]models.SubmissionBatch, error) {
	// Kullanıcının aktif paketini kontrol et / hiç yoksa ilk paketi oluştur (fazla boş paketleri de temizler)
	_, _ = r.GetOrCreateDraftBatch(ctx, userID, 12)

	rows, err := r.pool.Query(ctx, `
	SELECT b.id, b.user_id, b.batch_number, b.status,
	       (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id) AS actual_count,
	       (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id AND s.status IN ('draft', 'ai_pending')) AS draft_count,
	       b.max_photos, b.created_at, b.submitted_at, b.updated_at
	FROM submission_batches b
	WHERE b.user_id = $1
	ORDER BY b.batch_number DESC;
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var batches []models.SubmissionBatch
	for rows.Next() {
		var b models.SubmissionBatch
		var submittedAt *time.Time
		if err := rows.Scan(
			&b.ID, &b.UserID, &b.BatchNumber, &b.Status, &b.PhotoCount, &b.DraftCount,
			&b.MaxPhotos, &b.CreatedAt, &submittedAt, &b.UpdatedAt,
		); err != nil {
			return nil, err
		}
		b.SubmittedAt = submittedAt
		batches = append(batches, b)
	}
	return batches, rows.Err()
}
