package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"isaretle-iletisim/backend/internal/models"
)

// RefereeRepository uzman değerlendirmeleri, kullanıcı havuzu ve kara liste oylama sorgularını yönetir
type RefereeRepository struct {
	pool *pgxpool.Pool
}

// NewRefereeRepository yeni bir RefereeRepository örneği oluşturur
func NewRefereeRepository(pool *pgxpool.Pool) *RefereeRepository {
	return &RefereeRepository{pool: pool}
}

// GetPendingContributorBatches incelenmeyi bekleyen fotoğrafı olan kullanıcıları listeler
func (r *RefereeRepository) GetPendingContributorBatches(ctx context.Context, currentRefereeID string) ([]models.ContributorBatchResponse, error) {
	// Zaman aşımına uğramış (varsayılan 72 saati geçmiş) zimmet kilitlerini otomatik çöz
	_, _ = r.pool.Exec(ctx, `
		UPDATE users
		SET assigned_referee_id = NULL, claimed_at = NULL, updated_at = NOW()
		WHERE assigned_referee_id IS NOT NULL
		  AND COALESCE(claimed_at, updated_at) < NOW() - (
		      SELECT COALESCE(lock_timeout_hours, 72) * INTERVAL '1 hour'
		      FROM system_settings WHERE id = 1
		  );
	`)

	query := `
	SELECT 
		u.id AS user_id,
		u.full_name,
		u.email,
		COALESCE(u.reputation_score, 50.00) AS reputation_score,
		COALESCE(u.blacklist_status, 'none') AS blacklist_status,
		COUNT(s.id) AS pending_count,
		u.assigned_referee_id::text,
		ref.full_name AS assigned_referee_name,
		COALESCE(u.assigned_referee_id = $1, false) AS is_locked_to_me,
		MIN(s.created_at) AS oldest_submission
	FROM users u
	INNER JOIN submissions s ON s.user_id = u.id
	LEFT JOIN users ref ON ref.id = u.assigned_referee_id
	WHERE s.status = 'pending'
	  AND COALESCE(u.blacklist_status, 'none') != 'banned'
	GROUP BY u.id, u.full_name, u.email, u.reputation_score, u.blacklist_status, u.assigned_referee_id, ref.full_name
	ORDER BY is_locked_to_me DESC, pending_count DESC, oldest_submission ASC;
	`

	rows, err := r.pool.Query(ctx, query, currentRefereeID)
	if err != nil {
		return nil, fmt.Errorf("kullanıcı havuzu sorgulanamadı: %w", err)
	}
	defer rows.Close()

	var batches []models.ContributorBatchResponse
	for rows.Next() {
		var b models.ContributorBatchResponse
		var assignedRefID *string
		var assignedRefName *string
		var oldestSub time.Time

		if err := rows.Scan(
			&b.UserID,
			&b.FullName,
			&b.Email,
			&b.ReputationScore,
			&b.BlacklistStatus,
			&b.PendingSubmissionsCount,
			&assignedRefID,
			&assignedRefName,
			&b.IsLockedToMe,
			&oldestSub,
		); err != nil {
			return nil, fmt.Errorf("satır okuma hatası: %w", err)
		}

		b.AssignedRefereeID = assignedRefID
		b.AssignedRefereeName = assignedRefName
		b.CreatedAt = oldestSub
		batches = append(batches, b)
	}

	return batches, rows.Err()
}

// ClaimContributorBatch bir kullanıcının tüm bekleyen fotoğraflarını bir uzmana rezerve eder
func (r *RefereeRepository) ClaimContributorBatch(ctx context.Context, contributorID, refereeID string) error {
	query := `
	UPDATE users
	SET assigned_referee_id = $2,
	    claimed_at = COALESCE(claimed_at, NOW()),
	    updated_at = NOW()
	WHERE id = $1
	  AND role = 'contributor'
	  AND COALESCE(blacklist_status, 'none') != 'banned'
	  AND (assigned_referee_id IS NULL OR assigned_referee_id = $2);
	`
	cmdTag, err := r.pool.Exec(ctx, query, contributorID, refereeID)
	if err != nil {
		return fmt.Errorf("kullanıcı kilitlenemedi: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return errors.New("bu kullanıcının fotoğrafları şu anda başka bir uzman tarafından inceleniyor")
	}
	return nil
}

// ReleaseContributorBatch uzmanın incelemeyi bırakması durumunda kilidi kaldırır
func (r *RefereeRepository) ReleaseContributorBatch(ctx context.Context, contributorID, refereeID string) error {
	query := `
	UPDATE users
	SET assigned_referee_id = NULL, claimed_at = NULL, updated_at = NOW()
	WHERE id = $1 AND assigned_referee_id = $2;
	`
	_, err := r.pool.Exec(ctx, query, contributorID, refereeID)
	return err
}

// GetContributorSubmissionsForReview bir kullanıcının uzman onayındaki fotoğraflarını ve kullanıcı detayını getirir
func (r *RefereeRepository) GetContributorSubmissionsForReview(ctx context.Context, contributorID, requestingRefereeID string) (*models.User, []models.Submission, error) {
	// 1. Kullanıcıyı getir
	userQuery := `
	SELECT id, email, full_name, role, is_active, COALESCE(reputation_score, 50.00), COALESCE(blacklist_status, 'none'), blacklisted_reason, assigned_referee_id::text, created_at, updated_at
	FROM users
	WHERE id = $1;
	`
	var u models.User
	var assignedRef *string
	err := r.pool.QueryRow(ctx, userQuery, contributorID).Scan(
		&u.ID,
		&u.Email,
		&u.FullName,
		&u.Role,
		&u.IsActive,
		&u.ReputationScore,
		&u.BlacklistStatus,
		&u.BlacklistedReason,
		&assignedRef,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("kullanıcı bulunamadı: %w", err)
	}
	if u.Role != models.RoleContributor {
		return nil, nil, errors.New("yalnızca katılımcı hesaplarının gönderileri incelenebilir")
	}
	if assignedRef != nil && requestingRefereeID != "" && *assignedRef != requestingRefereeID {
		return nil, nil, errors.New("bu kullanıcının gönderileri şu anda başka bir uzman tarafından inceleniyor")
	}
	u.AssignedRefereeID = assignedRef

	// 2. Uzmana gidecek fotoğraf ve videoları getir
	subQuery := `
	SELECT id, user_id, COALESCE(sign_label, ''), COALESCE(dominant_hand, 'right'), COALESCE(media_type, 'image'), image_url, thumbnail_url, COALESCE(duration_ms, 0), status::text, rejection_reason, ai_validation_result, created_at, COALESCE(updated_at, created_at), referee_id, referee_decision, referee_note
	FROM submissions
	WHERE user_id = $1
	  AND status = 'pending'
	ORDER BY created_at ASC;
	`
	rows, err := r.pool.Query(ctx, subQuery, contributorID)
	if err != nil {
		return nil, nil, fmt.Errorf("gönderiler getirilemedi: %w", err)
	}
	defer rows.Close()

	var subs []models.Submission
	for rows.Next() {
		var s models.Submission
		var statusStr string
		var aiJSON []byte
		if err := rows.Scan(
			&s.ID,
			&s.UserID,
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
			return nil, nil, fmt.Errorf("gönderi okunamadı: %w", err)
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

	return &u, subs, rows.Err()
}

// ReviewSubmission uzmanın fotoğrafı onaylamasını, reddetmesini veya alakasız olarak işaretlemesini işler
func (r *RefereeRepository) ReviewSubmission(ctx context.Context, submissionID, refereeID, decision, note string) (*models.Submission, float64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)

	// 1. Gönderiyi getir
	var sub models.Submission
	var statusStr string
	var aiJSON []byte
	var currentUserID string
	err = tx.QueryRow(ctx, `
		SELECT id, user_id, COALESCE(sign_label, ''), COALESCE(dominant_hand, 'right'), COALESCE(media_type, 'image'), image_url, thumbnail_url, COALESCE(duration_ms, 0), status::text, rejection_reason, ai_validation_result, created_at, COALESCE(updated_at, created_at)
		FROM submissions
		WHERE id = $1
		FOR UPDATE;
	`, submissionID).Scan(
		&sub.ID,
		&currentUserID,
		&sub.SignLabel,
		&sub.DominantHand,
		&sub.MediaType,
		&sub.ImageURL,
		&sub.ThumbnailURL,
		&sub.DurationMs,
		&statusStr,
		&sub.RejectionReason,
		&aiJSON,
		&sub.CreatedAt,
		&sub.UpdatedAt,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("gönderi bulunamadı: %w", err)
	}
	sub.UserID = currentUserID
	sub.Status = models.SubmissionStatus(statusStr)
	if len(aiJSON) > 0 {
		var aiRes models.AIValidationResult
		if unmarshalErr := json.Unmarshal(aiJSON, &aiRes); unmarshalErr == nil {
			sub.AIValidationResult = &aiRes
		}
	}

	if sub.Status != models.StatusPending {
		return nil, 0, errors.New("bu gönderi zaten değerlendirilmiş veya henüz uzman onayına sunulmamış")
	}

	// 1.b Kullanıcının başka bir uzmana zimmetli olmadığını doğrula
	var assignedRefID *string
	err = tx.QueryRow(ctx, `
		SELECT assigned_referee_id::text
		FROM users
		WHERE id = $1
		FOR UPDATE;
	`, currentUserID).Scan(&assignedRefID)
	if err != nil {
		return nil, 0, fmt.Errorf("katılımcı bilgisi alınamadı: %w", err)
	}
	if assignedRefID == nil {
		return nil, 0, errors.New("değerlendirme yapmadan önce bu katılımcının paketini zimmetinize almalısınız")
	}
	if *assignedRefID != refereeID {
		return nil, 0, errors.New("bu kullanıcının fotoğrafları şu anda başka bir uzman tarafından inceleniyor")
	}

	// 2. Karar kuralları ve puanlama
	var newStatus string
	var scoreDelta float64
	var rejectionReason *string

	switch decision {
	case "approved":
		newStatus = "approved"
		scoreDelta = 0.25
	case "rejected":
		newStatus = "rejected"
		scoreDelta = 0.00
		noteTrimmed := strings.TrimSpace(note)
		if noteTrimmed != "" {
			rejectionReason = &noteTrimmed
		} else {
			defaultReason := "Uzman tarafından reddedildi"
			rejectionReason = &defaultReason
		}
	case "irrelevant":
		newStatus = "irrelevant"
		scoreDelta = -10.00
		noteTrimmed := strings.TrimSpace(note)
		if noteTrimmed != "" {
			rejectionReason = &noteTrimmed
		} else {
			defaultReason := "Alakasız veya kurallara uymayan görsel"
			rejectionReason = &defaultReason
		}
	default:
		return nil, 0, fmt.Errorf("geçersiz karar: %s", decision)
	}

	// 3. Gönderiyi güncelle
	_, err = tx.Exec(ctx, `
		UPDATE submissions
		SET status = $2,
		    referee_id = $3,
		    referee_decision = $4,
		    referee_note = $5,
		    rejection_reason = $6,
		    updated_at = NOW()
		WHERE id = $1;
	`, submissionID, newStatus, refereeID, decision, note, rejectionReason)
	if err != nil {
		return nil, 0, fmt.Errorf("gönderi güncellenemedi: %w", err)
	}

	// 4. Kullanıcının puanını güncelle
	var newReputation float64
	var currentBlacklistStatus string
	err = tx.QueryRow(ctx, `
		UPDATE users
		SET reputation_score = reputation_score + $2, updated_at = NOW()
		WHERE id = $1
		RETURNING reputation_score, COALESCE(blacklist_status, 'none');
	`, currentUserID, scoreDelta).Scan(&newReputation, &currentBlacklistStatus)
	if err != nil {
		return nil, 0, fmt.Errorf("kullanıcı puanı güncellenemedi: %w", err)
	}

	// 5. Yalnızca 'irrelevant' (alakasız görsel) kararı sonucunda kredi puanı 0 altına düştüyse otomatik kara listeye al
	// Normal 'rejected' (uzman reddi) kararları kara listeyi tetiklemez.
	if decision == "irrelevant" && newReputation < 0 && currentBlacklistStatus == "none" {
		reason := fmt.Sprintf("Düşük kredi notu (%.2f puan - 0 puanın altına düştü)", newReputation)
		_, err = tx.Exec(ctx, `
			UPDATE users
			SET blacklist_status = 'in_review',
			    blacklisted_reason = $2,
			    updated_at = NOW()
			WHERE id = $1;
		`, currentUserID, reason)
		if err != nil {
			return nil, 0, fmt.Errorf("kara listeye aktarılamadı: %w", err)
		}
	}

	// 6. Kullanıcının kalan incelenecek fotoğrafı var mı kontrol et
	var remainingPending int
	err = tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM submissions
		WHERE user_id = $1
		  AND status = 'pending';
	`, currentUserID).Scan(&remainingPending)
	if err != nil {
		return nil, 0, fmt.Errorf("kalan fotoğraf kontrolü yapılamadı: %w", err)
	}

	// Eğer tüm fotoğraflar incelendiyse kullanıcının kilidini kaldır
	if remainingPending == 0 {
		_, _ = tx.Exec(ctx, `UPDATE users SET assigned_referee_id = NULL, claimed_at = NULL WHERE id = $1;`, currentUserID)
	}

	// Kotası dolmuş ve içindeki tüm fotoğrafları uzman tarafından değerlendirilmiş paketleri 'completed' yap
	_, _ = tx.Exec(ctx, `
		UPDATE submission_batches b
		SET status = 'completed', updated_at = NOW()
		WHERE b.user_id = $1
		  AND (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id) >= b.max_photos
		  AND (SELECT COUNT(*) FROM submissions s WHERE s.batch_id = b.id AND s.status IN ('draft', 'ai_pending', 'pending')) = 0;
	`, currentUserID)

	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}

	sub.Status = models.SubmissionStatus(newStatus)
	sub.RefereeID = &refereeID
	sub.RefereeDecision = &decision
	sub.RefereeNote = &note
	sub.RejectionReason = rejectionReason

	return &sub, newReputation, nil
}

// FlagUserAsSpam uzmanın bir kullanıcıyı doğrudan spama sevk etmesini sağlar
func (r *RefereeRepository) FlagUserAsSpam(ctx context.Context, contributorID, refereeID, reason string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Kullanıcıyı kara liste incelemesine al (yalnızca aktif katılımcı hesapları sevk edilebilir)
	cmdTag, err := tx.Exec(ctx, `
		UPDATE users
		SET blacklist_status = 'in_review',
		    blacklisted_reason = $2,
		    updated_at = NOW()
		WHERE id = $1
		  AND role = 'contributor'
		  AND COALESCE(blacklist_status, 'none') != 'banned';
	`, contributorID, reason)
	if err != nil {
		return fmt.Errorf("kullanıcı kara listeye alınamadı: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return errors.New("yalnızca engellenmemiş katılımcı hesapları kara listeye sevk edilebilir")
	}

	// Uzmanın kendi ban oyunu kaydet
	_, err = tx.Exec(ctx, `
		INSERT INTO blacklist_votes (user_id, referee_id, vote, reason, created_at)
		VALUES ($1, $2, 'ban', $3, NOW())
		ON CONFLICT (user_id, referee_id)
		DO UPDATE SET vote = 'ban', reason = $3, created_at = NOW();
	`, contributorID, refereeID, reason)
	if err != nil {
		return fmt.Errorf("uzman oyu kaydedilemedi: %w", err)
	}

	// Eşik kontrolü yap
	if err := r.checkBlacklistConsensus(ctx, tx, contributorID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// GetBlacklistedUsers oylaması devam eden kara liste kullanıcılarını listeler
func (r *RefereeRepository) GetBlacklistedUsers(ctx context.Context, currentRefereeID string) ([]models.BlacklistUserResponse, error) {
	// Dinamik jüri boyutunu ve erken kapanma eşiğini sistem ayarlarından al
	var jurySize int = 3
	var voteThreshold int = 2
	_ = r.pool.QueryRow(ctx, `SELECT COALESCE(jury_size, 3), COALESCE(vote_threshold, 2) FROM system_settings WHERE id = 1;`).Scan(&jurySize, &voteThreshold)
	if jurySize <= 0 {
		jurySize = 3
	}
	if voteThreshold <= 0 {
		voteThreshold = 2
	}
	if voteThreshold > jurySize {
		voteThreshold = jurySize
	}

	query := `
	SELECT 
		u.id AS user_id,
		u.full_name,
		u.email,
		COALESCE(u.reputation_score, 50.00) AS reputation_score,
		u.blacklist_status,
		COALESCE(u.blacklisted_reason, '') AS blacklisted_reason,
		COUNT(v.id) FILTER (WHERE v.vote = 'ban') AS ban_votes,
		COUNT(v.id) FILTER (WHERE v.vote = 'forgive') AS forgive_votes,
		(SELECT vote FROM blacklist_votes WHERE user_id = u.id AND referee_id = $1) AS my_vote
	FROM users u
	LEFT JOIN blacklist_votes v ON v.user_id = u.id
	WHERE u.blacklist_status = 'in_review'
	GROUP BY u.id, u.full_name, u.email, u.reputation_score, u.blacklist_status, u.blacklisted_reason
	ORDER BY ban_votes DESC, u.updated_at DESC;
	`

	rows, err := r.pool.Query(ctx, query, currentRefereeID)
	if err != nil {
		return nil, fmt.Errorf("kara liste kullanıcıları sorgulanamadı: %w", err)
	}

	var list []models.BlacklistUserResponse
	var userIDs []string
	for rows.Next() {
		var item models.BlacklistUserResponse
		var myVote *string
		if err := rows.Scan(
			&item.UserID,
			&item.FullName,
			&item.Email,
			&item.ReputationScore,
			&item.BlacklistStatus,
			&item.BlacklistedReason,
			&item.BanVotesCount,
			&item.ForgiveVotesCount,
			&myVote,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("satır okunamadı: %w", err)
		}
		item.TotalRefereesCount = jurySize
		item.VoteThreshold = voteThreshold
		item.CurrentUserVote = myVote
		userIDs = append(userIDs, item.UserID)
		list = append(list, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// N+1 sorguyu önlemek için tüm kara liste kullanıcılarının 'irrelevant' kanıtlarını tek sorguda çek
	if len(userIDs) > 0 {
		subRows, subErr := r.pool.Query(ctx, `
			WITH ranked AS (
				SELECT id, user_id, COALESCE(sign_label, '') AS sign_label, COALESCE(media_type, 'image') AS media_type,
				       image_url, thumbnail_url, COALESCE(duration_ms, 0) AS duration_ms, status::text AS status,
				       rejection_reason, created_at, COALESCE(updated_at, created_at) AS updated_at,
				       ROW_NUMBER() OVER (PARTITION BY user_id ORDER BY created_at DESC) AS rn
				FROM submissions
				WHERE user_id = ANY($1::uuid[])
				  AND status = 'irrelevant'
			)
			SELECT id, user_id, sign_label, media_type, image_url, thumbnail_url, duration_ms, status, rejection_reason, created_at, updated_at
			FROM ranked
			WHERE rn <= 6
			ORDER BY user_id, created_at DESC;
		`, userIDs)
		if subErr == nil {
			subsByUser := make(map[string][]models.Submission)
			for subRows.Next() {
				var s models.Submission
				var sStatus string
				if scanErr := subRows.Scan(&s.ID, &s.UserID, &s.SignLabel, &s.MediaType, &s.ImageURL, &s.ThumbnailURL, &s.DurationMs, &sStatus, &s.RejectionReason, &s.CreatedAt, &s.UpdatedAt); scanErr == nil {
					s.Status = models.SubmissionStatus(sStatus)
					subsByUser[s.UserID] = append(subsByUser[s.UserID], s)
				}
			}
			subRows.Close()
			for i := range list {
				if subs, ok := subsByUser[list[i].UserID]; ok {
					list[i].Submissions = subs
				}
			}
		}
	}

	return list, nil
}

// VoteBlacklist bir uzmanın kara liste kullanıcısına oy vermesini kaydeder ve karar oranını değerlendirir
func (r *RefereeRepository) VoteBlacklist(ctx context.Context, contributorID, refereeID, vote, reason string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Kullanıcının satırını kilitle, katılımcı olduğunu ve inceleme (in_review) aşamasında olduğunu doğrula
	var targetRole string
	var targetBlacklistStatus string
	err = tx.QueryRow(ctx, `
		SELECT role, COALESCE(blacklist_status, 'none')
		FROM users
		WHERE id = $1
		FOR UPDATE;
	`, contributorID).Scan(&targetRole, &targetBlacklistStatus)
	if err != nil {
		return errors.New("oylanacak kullanıcı bulunamadı")
	}
	if targetRole != string(models.RoleContributor) {
		return errors.New("yalnızca katılımcı hesapları için kara liste oylaması yapılabilir")
	}
	if targetBlacklistStatus != "in_review" {
		return errors.New("bu kullanıcı şu anda kara liste oylamasında değil")
	}

	// Oyu kaydet veya güncelle
	_, err = tx.Exec(ctx, `
		INSERT INTO blacklist_votes (user_id, referee_id, vote, reason, created_at)
		VALUES ($1, $2, $3, $4, NOW())
		ON CONFLICT (user_id, referee_id)
		DO UPDATE SET vote = $3, reason = $4, created_at = NOW();
	`, contributorID, refereeID, vote, reason)
	if err != nil {
		return fmt.Errorf("oy kaydedilemedi: %w", err)
	}

	// Eşik kontrolü yap
	if err := r.checkBlacklistConsensus(ctx, tx, contributorID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// checkBlacklistConsensus dinamik Jüri Motoru oy eşiğini (vote_threshold) kontrol eder;
// çoğunluk (eşik) sağlandığı anda erken kapanma (early exit) ile kullanıcıyı banlar veya affeder
func (r *RefereeRepository) checkBlacklistConsensus(ctx context.Context, tx pgx.Tx, contributorID string) error {
	var voteThreshold int = 2
	_ = tx.QueryRow(ctx, `SELECT COALESCE(vote_threshold, 2) FROM system_settings WHERE id = 1;`).Scan(&voteThreshold)
	if voteThreshold < 1 {
		voteThreshold = 1
	}

	var totalReferees int
	err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'referee' AND is_active = true;`).Scan(&totalReferees)
	if err != nil || totalReferees == 0 {
		totalReferees = 1
	}
	// Eğer aktif uzman sayısı belirlenen eşikten azsa, mevcut uzman sayısına göre erken kapanma sağla
	if totalReferees < voteThreshold {
		voteThreshold = totalReferees
	}

	var banVotes, forgiveVotes int
	err = tx.QueryRow(ctx, `
		SELECT 
			COUNT(*) FILTER (WHERE vote = 'ban'),
			COUNT(*) FILTER (WHERE vote = 'forgive')
		FROM blacklist_votes
		WHERE user_id = $1;
	`, contributorID).Scan(&banVotes, &forgiveVotes)
	if err != nil {
		return fmt.Errorf("oylar sayılamadı: %w", err)
	}

	if banVotes >= voteThreshold {
		// Erken kapanma: Sistemden at (Banla)
		_, err = tx.Exec(ctx, `
			UPDATE users
			SET blacklist_status = 'banned',
			    is_active = false,
			    assigned_referee_id = NULL,
			    claimed_at = NULL,
			    updated_at = NOW()
			WHERE id = $1;
		`, contributorID)
		if err != nil {
			return fmt.Errorf("kullanıcı banlanamadı: %w", err)
		}
	} else if forgiveVotes >= voteThreshold {
		// Erken kapanma: Affet, puanı tekrar 50.00'ye getir ve kara listeyi temizle
		_, err = tx.Exec(ctx, `
			UPDATE users
			SET blacklist_status = 'none',
			    reputation_score = 50.00,
			    blacklisted_reason = NULL,
			    updated_at = NOW()
			WHERE id = $1;
		`, contributorID)
		if err != nil {
			return fmt.Errorf("kullanıcı affedilemedi: %w", err)
		}
		_, _ = tx.Exec(ctx, `DELETE FROM blacklist_votes WHERE user_id = $1;`, contributorID)
	}

	return nil
}
