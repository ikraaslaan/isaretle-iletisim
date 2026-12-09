package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"
	"isaretle-iletisim/backend/internal/models"
)

func toTurkishUpperRepo(s string) string {
	return strings.ToUpperSpecial(unicode.TurkishCase, strings.TrimSpace(s))
}

// AdminRepository yönetici panelinin 5 ana modülü için veritabanı işlemlerini yönetir
type AdminRepository struct {
	pool *pgxpool.Pool
}

// NewAdminRepository yeni bir AdminRepository oluşturur
func NewAdminRepository(pool *pgxpool.Pool) *AdminRepository {
	return &AdminRepository{pool: pool}
}

// GetSystemSettings sistemin dinamik jüri ve kota ayarlarını getirir
func (r *AdminRepository) GetSystemSettings(ctx context.Context) (models.SystemSettings, error) {
	s := models.SystemSettings{
		DefaultSignQuota: 1000,
		JurySize:         3,
		VoteThreshold:    2,
		LockTimeoutHours: 72,
		UpdatedAt:        time.Now(),
	}
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(default_sign_quota, 1000), COALESCE(jury_size, 3), COALESCE(vote_threshold, 2), COALESCE(lock_timeout_hours, 72), COALESCE(updated_at, NOW())
		FROM system_settings
		WHERE id = 1;
	`).Scan(&s.DefaultSignQuota, &s.JurySize, &s.VoteThreshold, &s.LockTimeoutHours, &s.UpdatedAt)
	if err != nil {
		return s, nil
	}
	return s, nil
}

// UpdateSystemSettings jüri motoru ve varsayılan kota ayarlarını günceller
func (r *AdminRepository) UpdateSystemSettings(ctx context.Context, req models.UpdateJurySettingsRequest) (models.SystemSettings, error) {
	if req.DefaultSignQuota <= 0 {
		req.DefaultSignQuota = 1000
	}
	if req.JurySize <= 0 {
		req.JurySize = 3
	}
	if req.VoteThreshold <= 0 {
		req.VoteThreshold = 2
	}
	if req.VoteThreshold > req.JurySize {
		req.VoteThreshold = req.JurySize
	}
	if req.LockTimeoutHours <= 0 {
		req.LockTimeoutHours = 72
	}

	var s models.SystemSettings
	err := r.pool.QueryRow(ctx, `
		INSERT INTO system_settings (id, default_sign_quota, jury_size, vote_threshold, lock_timeout_hours, updated_at)
		VALUES (1, $1, $2, $3, $4, NOW())
		ON CONFLICT (id) DO UPDATE
		SET default_sign_quota = EXCLUDED.default_sign_quota,
		    jury_size = EXCLUDED.jury_size,
		    vote_threshold = EXCLUDED.vote_threshold,
		    lock_timeout_hours = EXCLUDED.lock_timeout_hours,
		    updated_at = NOW()
		RETURNING default_sign_quota, jury_size, vote_threshold, lock_timeout_hours, updated_at;
	`, req.DefaultSignQuota, req.JurySize, req.VoteThreshold, req.LockTimeoutHours).Scan(
		&s.DefaultSignQuota, &s.JurySize, &s.VoteThreshold, &s.LockTimeoutHours, &s.UpdatedAt,
	)
	if err != nil {
		return s, fmt.Errorf("sistem ayarları güncellenemedi: %w", err)
	}
	return s, nil
}

// GetOverview 1. Sekme (Genel Bakış) istatistiklerini ve özet tablolarını döner
func (r *AdminRepository) GetOverview(ctx context.Context) (*models.AdminOverviewResponse, error) {
	settings, _ := r.GetSystemSettings(ctx)
	resp := &models.AdminOverviewResponse{
		Settings: settings,
	}

	// Kullanıcı sayıları
	_ = r.pool.QueryRow(ctx, `
		SELECT 
			COUNT(*) FILTER (WHERE role = 'contributor'),
			COUNT(*) FILTER (WHERE role = 'referee' AND is_active = true),
			COUNT(*) FILTER (WHERE role = 'referee'),
			COUNT(*) FILTER (WHERE blacklist_status = 'in_review'),
			COUNT(*) FILTER (WHERE blacklist_status = 'banned')
		FROM users;
	`).Scan(
		&resp.TotalContributors,
		&resp.ActiveReferees,
		&resp.TotalReferees,
		&resp.InReviewUsers,
		&resp.BannedUsers,
	)

	// Gönderi ve Kalıcı Arşiv sayıları
	_ = r.pool.QueryRow(ctx, `
		SELECT 
			COUNT(*),
			COUNT(*) FILTER (WHERE status = 'approved'),
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = true),
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = false),
			COUNT(*) FILTER (WHERE status = 'pending'),
			COUNT(*) FILTER (WHERE status = 'rejected'),
			COUNT(*) FILTER (WHERE status = 'irrelevant'),
			COUNT(*) FILTER (WHERE status IN ('draft', 'ai_pending'))
		FROM submissions;
	`).Scan(
		&resp.TotalSubmissions,
		&resp.ApprovedSubmissions,
		&resp.ArchivedSubmissions,
		&resp.IncomingApprovedSubmissions,
		&resp.PendingSubmissions,
		&resp.RejectedSubmissions,
		&resp.SpamSubmissions,
		&resp.DraftSubmissions,
	)

	// Acil kelime sayısı
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM sign_settings WHERE is_urgent = true AND is_disabled = false;`).Scan(&resp.UrgentSignsCount)

	// En çok veri biriken ilk 8 kelime
	topSigns, _ := r.GetSignProgressList(ctx, "active_data", "", 8)
	resp.TopSigns = topSigns

	// Acil veri bekleyen kelimeler
	urgentSigns, _ := r.GetSignProgressList(ctx, "urgent", "", 8)
	resp.UrgentSigns = urgentSigns

	// Kotası dolmuş kelime sayısı
	_ = r.pool.QueryRow(ctx, `
		WITH counts AS (
			SELECT UPPER(sign_label) AS lbl, COUNT(*) AS app_cnt
			FROM submissions
			WHERE status = 'approved'
			GROUP BY UPPER(sign_label)
		)
		SELECT COUNT(*)
		FROM counts c
		LEFT JOIN sign_settings ss ON UPPER(ss.sign_label) = c.lbl
		WHERE c.app_cnt >= COALESCE(ss.target_quota, $1);
	`, settings.DefaultSignQuota).Scan(&resp.CompletedSignsCount)

	// Zimmetli (kilitli) paketler
	lockedBatches, _ := r.GetAllLockedBatches(ctx, settings.LockTimeoutHours)
	resp.LockedBatchesCount = len(lockedBatches)
	var overdue []models.LockedBatchItem
	for _, b := range lockedBatches {
		if b.IsOverdue {
			overdue = append(overdue, b)
		}
	}
	if overdue == nil {
		overdue = []models.LockedBatchItem{}
	}
	resp.OverdueBatchesCount = len(overdue)
	resp.OverdueBatches = overdue

	return resp, nil
}

// GetSignSettingsMap veritabanındaki özel kelime ayarlarını ve arşiv/onay/bekleyen sayılarını harita olarak döner
func (r *AdminRepository) GetSignSettingsMap(ctx context.Context) (map[string]models.SignTaskItem, int, error) {
	settings, _ := r.GetSystemSettings(ctx)
	defaultQuota := settings.DefaultSignQuota

	query := `
	WITH sub_counts AS (
		SELECT 
			UPPER(TRIM(sign_label)) AS lbl,
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = true) AS archived_cnt,
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = false) AS incoming_cnt,
			COUNT(*) FILTER (WHERE status = 'approved') AS approved_cnt,
			COUNT(*) FILTER (WHERE status = 'pending') AS pending_cnt,
			COUNT(*) FILTER (WHERE status IN ('rejected', 'irrelevant')) AS rejected_cnt,
			COUNT(*) AS total_cnt
		FROM submissions
		WHERE TRIM(COALESCE(sign_label, '')) != ''
		GROUP BY UPPER(TRIM(sign_label))
	),
	combined AS (
		SELECT 
			COALESCE(ss.sign_label, sc.lbl) AS sign_label,
			COALESCE(sc.archived_cnt, 0) AS archived_cnt,
			COALESCE(sc.incoming_cnt, 0) AS incoming_cnt,
			COALESCE(sc.approved_cnt, 0) AS approved_cnt,
			COALESCE(sc.pending_cnt, 0) AS pending_cnt,
			COALESCE(sc.rejected_cnt, 0) AS rejected_cnt,
			COALESCE(sc.total_cnt, 0) AS total_cnt,
			COALESCE(ss.target_quota, $1) AS target_quota,
			COALESCE(ss.is_disabled, false) AS is_disabled,
			COALESCE(ss.is_urgent, false) AS is_urgent
		FROM sub_counts sc
		FULL OUTER JOIN sign_settings ss ON UPPER(TRIM(ss.sign_label)) = sc.lbl
	)
	SELECT sign_label, archived_cnt, incoming_cnt, approved_cnt, pending_cnt, rejected_cnt, total_cnt, target_quota, is_disabled, is_urgent
	FROM combined;
	`

	rows, err := r.pool.Query(ctx, query, defaultQuota)
	if err != nil {
		return nil, defaultQuota, err
	}
	defer rows.Close()

	res := make(map[string]models.SignTaskItem)
	for rows.Next() {
		var item models.SignTaskItem
		if err := rows.Scan(
			&item.SignLabel,
			&item.ArchivedCount,
			&item.IncomingApprovedCount,
			&item.ApprovedCount,
			&item.PendingCount,
			&item.RejectedCount,
			&item.TotalCount,
			&item.TargetQuota,
			&item.IsDisabled,
			&item.IsUrgent,
		); err == nil {
			if item.TargetQuota <= 0 {
				item.TargetQuota = defaultQuota
			}
			item.IsQuotaFull = item.ApprovedCount >= item.TargetQuota
			item.ProgressPct = math.Min(100, math.Round((float64(item.ArchivedCount)*1000.0)/float64(item.TargetQuota))/10.0)
			res[toTurkishUpperRepo(item.SignLabel)] = item
		}
	}

	return res, defaultQuota, nil
}

// GetSignProgressList veritabanında kaydı veya gönderisi olan kelimeleri ilerleme durumuna göre listeler
func (r *AdminRepository) GetSignProgressList(ctx context.Context, filterMode string, search string, limit int) ([]models.SignTaskItem, error) {
	settings, _ := r.GetSystemSettings(ctx)
	defaultQuota := settings.DefaultSignQuota
	if limit <= 0 {
		limit = 100
	}

	query := `
	WITH sub_counts AS (
		SELECT 
			UPPER(TRIM(sign_label)) AS lbl,
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = true) AS archived_cnt,
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = false) AS incoming_cnt,
			COUNT(*) FILTER (WHERE status = 'approved') AS approved_cnt,
			COUNT(*) FILTER (WHERE status = 'pending') AS pending_cnt,
			COUNT(*) FILTER (WHERE status IN ('rejected', 'irrelevant')) AS rejected_cnt,
			COUNT(*) AS total_cnt
		FROM submissions
		WHERE TRIM(COALESCE(sign_label, '')) != ''
		GROUP BY UPPER(TRIM(sign_label))
	),
	combined AS (
		SELECT 
			UPPER(TRIM(COALESCE(ss.sign_label, sc.lbl))) AS sign_label,
			COALESCE(sc.archived_cnt, 0) AS archived_cnt,
			COALESCE(sc.incoming_cnt, 0) AS incoming_cnt,
			COALESCE(sc.approved_cnt, 0) AS approved_cnt,
			COALESCE(sc.pending_cnt, 0) AS pending_cnt,
			COALESCE(sc.rejected_cnt, 0) AS rejected_cnt,
			COALESCE(sc.total_cnt, 0) AS total_cnt,
			COALESCE(ss.target_quota, $1) AS target_quota,
			COALESCE(ss.is_disabled, false) AS is_disabled,
			COALESCE(ss.is_urgent, false) AS is_urgent
		FROM sub_counts sc
		FULL OUTER JOIN sign_settings ss ON UPPER(TRIM(ss.sign_label)) = sc.lbl
	)
	SELECT sign_label, archived_cnt, incoming_cnt, approved_cnt, pending_cnt, rejected_cnt, total_cnt, target_quota, is_disabled, is_urgent
	FROM combined
	WHERE ($2 = '' OR sign_label ILIKE '%' || $2 || '%')
	  AND (
	      $3 = '' OR $3 = 'all'
	      OR ($3 = 'urgent' AND is_urgent = true)
	      OR ($3 = 'disabled' AND (is_disabled = true OR approved_cnt >= target_quota))
	      OR ($3 = 'active_data' AND total_cnt > 0)
	      OR ($3 = 'incoming' AND incoming_cnt > 0)
	      OR ($3 = 'archived' AND archived_cnt > 0)
	  )
	ORDER BY incoming_cnt DESC, archived_cnt DESC, approved_cnt DESC, total_cnt DESC, sign_label ASC
	LIMIT $4;
	`

	rows, err := r.pool.Query(ctx, query, defaultQuota, strings.TrimSpace(search), filterMode, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.SignTaskItem
	for rows.Next() {
		var item models.SignTaskItem
		if err := rows.Scan(
			&item.SignLabel,
			&item.ArchivedCount,
			&item.IncomingApprovedCount,
			&item.ApprovedCount,
			&item.PendingCount,
			&item.RejectedCount,
			&item.TotalCount,
			&item.TargetQuota,
			&item.IsDisabled,
			&item.IsUrgent,
		); err == nil {
			if item.TargetQuota <= 0 {
				item.TargetQuota = defaultQuota
			}
			item.IsQuotaFull = item.ApprovedCount >= item.TargetQuota
			item.ProgressPct = math.Min(100, math.Round((float64(item.ArchivedCount)*1000.0)/float64(item.TargetQuota))/10.0)
			list = append(list, item)
		}
	}
	if list == nil {
		list = []models.SignTaskItem{}
	}
	return list, nil
}

// UpsertSignSetting bir kelimenin kota, pasiflik ve acil görev durumunu günceller
func (r *AdminRepository) UpsertSignSetting(ctx context.Context, req models.UpdateSignSettingRequest) (*models.SignTaskItem, error) {
	label := toTurkishUpperRepo(req.SignLabel)
	if label == "" {
		return nil, errors.New("kelime etiketi boş olamaz")
	}
	if req.TargetQuota <= 0 {
		req.TargetQuota = 1000
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO sign_settings (sign_label, target_quota, is_disabled, is_urgent, updated_at)
		VALUES ($1, $2, $3, $4, NOW())
		ON CONFLICT (sign_label) DO UPDATE
		SET target_quota = EXCLUDED.target_quota,
		    is_disabled = EXCLUDED.is_disabled,
		    is_urgent = EXCLUDED.is_urgent,
		    updated_at = NOW();
	`, label, req.TargetQuota, req.IsDisabled, req.IsUrgent)
	if err != nil {
		return nil, fmt.Errorf("kelime ayarı kaydedilemedi: %w", err)
	}

	var item models.SignTaskItem
	item.SignLabel = label
	item.TargetQuota = req.TargetQuota
	item.IsDisabled = req.IsDisabled
	item.IsUrgent = req.IsUrgent

	_ = r.pool.QueryRow(ctx, `
		SELECT 
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = true),
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = false),
			COUNT(*) FILTER (WHERE status = 'approved'),
			COUNT(*) FILTER (WHERE status = 'pending'),
			COUNT(*) FILTER (WHERE status IN ('rejected', 'irrelevant')),
			COUNT(*)
		FROM submissions
		WHERE UPPER(TRIM(sign_label)) = $1;
	`, label).Scan(&item.ArchivedCount, &item.IncomingApprovedCount, &item.ApprovedCount, &item.PendingCount, &item.RejectedCount, &item.TotalCount)

	item.IsQuotaFull = item.ApprovedCount >= item.TargetQuota
	item.ProgressPct = math.Min(100, math.Round((float64(item.ArchivedCount)*1000.0)/float64(item.TargetQuota))/10.0)
	return &item, nil
}

// GetAllLockedBatches şu anda uzmanların üzerinde zimmetli olan tüm kullanıcı paketlerini getirir
func (r *AdminRepository) GetAllLockedBatches(ctx context.Context, timeoutHours int) ([]models.LockedBatchItem, error) {
	if timeoutHours <= 0 {
		timeoutHours = 72
	}
	query := `
	SELECT 
		u.id AS contributor_id,
		u.full_name AS contributor_name,
		ref.id AS referee_id,
		ref.full_name AS referee_name,
		COUNT(s.id) FILTER (WHERE s.status = 'pending') AS pending_count,
		COALESCE(u.claimed_at, u.updated_at) AS claimed_at,
		EXTRACT(EPOCH FROM (NOW() - COALESCE(u.claimed_at, u.updated_at))) / 3600.0 AS locked_hours
	FROM users u
	INNER JOIN users ref ON ref.id = u.assigned_referee_id
	LEFT JOIN submissions s ON s.user_id = u.id
	WHERE u.assigned_referee_id IS NOT NULL
	GROUP BY u.id, u.full_name, ref.id, ref.full_name, u.claimed_at, u.updated_at
	ORDER BY locked_hours DESC;
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.LockedBatchItem
	for rows.Next() {
		var b models.LockedBatchItem
		if err := rows.Scan(
			&b.ContributorID,
			&b.ContributorName,
			&b.RefereeID,
			&b.RefereeName,
			&b.PendingCount,
			&b.ClaimedAt,
			&b.LockedHours,
		); err == nil {
			b.LockedHours = math.Round(b.LockedHours*10) / 10
			if b.LockedHours < 0 {
				b.LockedHours = 0
			}
			b.IsOverdue = b.LockedHours >= float64(timeoutHours)
			list = append(list, b)
		}
	}
	if list == nil {
		list = []models.LockedBatchItem{}
	}
	return list, nil
}

// GetRefereesWithPerformance 3. Sekme (Uzman Yönetimi) için uzmanları, bias (sapma) analizini ve zimmetlerini döner
func (r *AdminRepository) GetRefereesWithPerformance(ctx context.Context) ([]models.RefereePerformanceItem, error) {
	settings, _ := r.GetSystemSettings(ctx)
	allLocks, _ := r.GetAllLockedBatches(ctx, settings.LockTimeoutHours)
	locksByRef := make(map[string][]models.LockedBatchItem)
	for _, l := range allLocks {
		locksByRef[l.RefereeID] = append(locksByRef[l.RefereeID], l)
	}

	query := `
	SELECT 
		u.id,
		u.email,
		u.full_name,
		u.is_active,
		u.created_at,
		COUNT(s.id) AS total_reviewed,
		COUNT(s.id) FILTER (WHERE s.referee_decision = 'approved' OR s.status = 'approved') AS approved_cnt,
		COUNT(s.id) FILTER (WHERE s.referee_decision = 'rejected' OR s.status = 'rejected') AS rejected_cnt,
		COUNT(s.id) FILTER (WHERE s.referee_decision = 'irrelevant' OR s.status = 'irrelevant') AS irrelevant_cnt
	FROM users u
	LEFT JOIN submissions s ON s.referee_id = u.id
	WHERE u.role = 'referee'
	GROUP BY u.id, u.email, u.full_name, u.is_active, u.created_at
	ORDER BY u.is_active DESC, total_reviewed DESC, u.created_at DESC;
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("uzman performans listesi alınamadı: %w", err)
	}
	defer rows.Close()

	var list []models.RefereePerformanceItem
	var globalReviewed, globalApproved, globalRejected, globalSpam int

	for rows.Next() {
		var item models.RefereePerformanceItem
		if err := rows.Scan(
			&item.ID,
			&item.Email,
			&item.FullName,
			&item.IsActive,
			&item.CreatedAt,
			&item.TotalReviewed,
			&item.ApprovedCount,
			&item.RejectedCount,
			&item.IrrelevantCount,
		); err != nil {
			return nil, err
		}

		if item.TotalReviewed > 0 {
			item.ApprovalRate = math.Round(float64(item.ApprovedCount)*1000.0/float64(item.TotalReviewed)) / 10.0
			item.RejectionRate = math.Round(float64(item.RejectedCount)*1000.0/float64(item.TotalReviewed)) / 10.0
			item.IrrelevantRate = math.Round(float64(item.IrrelevantCount)*1000.0/float64(item.TotalReviewed)) / 10.0
		}

		globalReviewed += item.TotalReviewed
		globalApproved += item.ApprovedCount
		globalRejected += item.RejectedCount
		globalSpam += item.IrrelevantCount

		item.LockedBatches = locksByRef[item.ID]
		if item.LockedBatches == nil {
			item.LockedBatches = []models.LockedBatchItem{}
		}
		list = append(list, item)
	}

	// Sistem genel ortalamaları üzerinden Bias (Saptırma) analizi
	avgApproval := 70.0
	avgRejection := 25.0
	avgSpam := 5.0
	if globalReviewed > 0 {
		avgApproval = float64(globalApproved) * 100.0 / float64(globalReviewed)
		avgRejection = float64(globalRejected) * 100.0 / float64(globalReviewed)
		avgSpam = float64(globalSpam) * 100.0 / float64(globalReviewed)
	}

	for i := range list {
		ref := &list[i]
		if ref.TotalReviewed < 5 {
			ref.BiasStatus = "insufficient_data"
			ref.BiasLabel = "Yetersiz Veri (<5 İnceleme)"
			continue
		}
		if ref.IrrelevantRate >= 35.0 || (ref.IrrelevantRate-avgSpam) >= 25.0 {
			ref.BiasStatus = "high_spam"
			ref.BiasLabel = "Aşırı Ceza/Spam Eğilimi"
		} else if ref.RejectionRate >= 75.0 || (ref.RejectionRate-avgRejection) >= 30.0 {
			ref.BiasStatus = "high_rejection"
			ref.BiasLabel = "Yüksek Ret Eğilimi (Sert)"
		} else if ref.TotalReviewed >= 10 && ref.ApprovalRate >= 96.0 && (ref.ApprovalRate-avgApproval) >= 15.0 {
			ref.BiasStatus = "high_approval"
			ref.BiasLabel = "Aşırı Onay Eğilimi (Gevşek)"
		} else {
			ref.BiasStatus = "normal"
			ref.BiasLabel = "Dengeli / Normal"
		}
	}

	if list == nil {
		list = []models.RefereePerformanceItem{}
	}
	return list, nil
}

// UpdateRefereeStatus uzman yetkisini dondurur veya aktifleştirir; dondurulursa zimmetlerini boşa çıkarır
func (r *AdminRepository) UpdateRefereeStatus(ctx context.Context, refereeID string, isActive bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	cmd, err := tx.Exec(ctx, `
		UPDATE users
		SET is_active = $2, updated_at = NOW()
		WHERE id = $1 AND role = 'referee';
	`, refereeID, isActive)
	if err != nil {
		return fmt.Errorf("uzman durumu güncellenemedi: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return errors.New("uzman bulunamadı")
	}

	if !isActive {
		// Pasife alınan uzmanın üzerindeki zimmetleri genel havuza geri aktar
		_, _ = tx.Exec(ctx, `
			UPDATE users
			SET assigned_referee_id = NULL, claimed_at = NULL, updated_at = NOW()
			WHERE assigned_referee_id = $1;
		`, refereeID)
	}

	return tx.Commit(ctx)
}

// ForceUnlockBatch yöneticinin takılı kalan veya 72 saati geçen bir zimmeti zorla çözmesini sağlar
func (r *AdminRepository) ForceUnlockBatch(ctx context.Context, contributorID string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE users
		SET assigned_referee_id = NULL, claimed_at = NULL, updated_at = NOW()
		WHERE id = $1;
	`, contributorID)
	return err
}

// ForceUnlockAllOverdue 72 saati (veya belirlenen eşiği) aşan tüm zimmet kilitlerini topluca çözer
func (r *AdminRepository) ForceUnlockAllOverdue(ctx context.Context) (int64, error) {
	cmd, err := r.pool.Exec(ctx, `
		UPDATE users
		SET assigned_referee_id = NULL, claimed_at = NULL, updated_at = NOW()
		WHERE assigned_referee_id IS NOT NULL
		  AND COALESCE(claimed_at, updated_at) < NOW() - (
		      SELECT COALESCE(lock_timeout_hours, 72) * INTERVAL '1 hour'
		      FROM system_settings WHERE id = 1
		  );
	`)
	if err != nil {
		return 0, err
	}
	return cmd.RowsAffected(), nil
}

// GetUsersForModeration 4. Sekme (Kullanıcılar & Moderasyon) için katılımcıları ve kara liste durumlarını getirir
func (r *AdminRepository) GetUsersForModeration(ctx context.Context, filter string, search string) ([]models.AdminUserModerationItem, error) {
	query := `
	SELECT 
		u.id,
		u.full_name,
		u.email,
		u.role,
		u.is_active,
		COALESCE(u.reputation_score, 50.00) AS reputation_score,
		COALESCE(u.blacklist_status, 'none') AS blacklist_status,
		COALESCE(u.blacklisted_reason, '') AS blacklisted_reason,
		COUNT(DISTINCT s.id) FILTER (WHERE s.status = 'approved') AS approved_cnt,
		COUNT(DISTINCT s.id) FILTER (WHERE s.status = 'pending') AS pending_cnt,
		COUNT(DISTINCT s.id) FILTER (WHERE s.status = 'rejected') AS rejected_cnt,
		COUNT(DISTINCT s.id) FILTER (WHERE s.status = 'irrelevant') AS irrelevant_cnt,
		(SELECT COUNT(*) FROM blacklist_votes bv WHERE bv.user_id = u.id AND bv.vote = 'ban') AS ban_votes,
		(SELECT COUNT(*) FROM blacklist_votes bv WHERE bv.user_id = u.id AND bv.vote = 'forgive') AS forgive_votes,
		u.created_at
	FROM users u
	LEFT JOIN submissions s ON s.user_id = u.id
	WHERE u.role = 'contributor'
	  AND ($1 = '' OR u.full_name ILIKE '%' || $1 || '%' OR u.email ILIKE '%' || $1 || '%')
	  AND (
	      $2 = '' OR $2 = 'all'
	      OR ($2 = 'in_review' AND u.blacklist_status = 'in_review')
	      OR ($2 = 'banned' AND (u.blacklist_status = 'banned' OR u.is_active = false))
	      OR ($2 = 'low_score' AND COALESCE(u.reputation_score, 50.00) < 20.00)
	      OR ($2 = 'active' AND u.blacklist_status = 'none' AND u.is_active = true)
	  )
	GROUP BY u.id, u.full_name, u.email, u.role, u.is_active, u.reputation_score, u.blacklist_status, u.blacklisted_reason, u.created_at
	ORDER BY 
		CASE WHEN u.blacklist_status = 'in_review' THEN 0 WHEN u.blacklist_status = 'banned' THEN 1 ELSE 2 END ASC,
		u.reputation_score ASC,
		u.created_at DESC;
	`

	rows, err := r.pool.Query(ctx, query, strings.TrimSpace(search), strings.TrimSpace(filter))
	if err != nil {
		return nil, fmt.Errorf("kullanıcı moderasyon listesi alınamadı: %w", err)
	}
	defer rows.Close()

	var list []models.AdminUserModerationItem
	var sampleUserIDs []string
	for rows.Next() {
		var item models.AdminUserModerationItem
		if err := rows.Scan(
			&item.ID,
			&item.FullName,
			&item.Email,
			&item.Role,
			&item.IsActive,
			&item.ReputationScore,
			&item.BlacklistStatus,
			&item.BlacklistedReason,
			&item.ApprovedCount,
			&item.PendingCount,
			&item.RejectedCount,
			&item.IrrelevantCount,
			&item.BanVotesCount,
			&item.ForgiveVotesCount,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		if item.BlacklistStatus != "none" || item.IrrelevantCount > 0 {
			sampleUserIDs = append(sampleUserIDs, item.ID)
		}
		list = append(list, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// N+1 sorgu ve havuz kilitlenmesini önlemek için örnek ihlal kayıtlarını tek toplu sorguda çek
	if len(sampleUserIDs) > 0 {
		subRows, subErr := r.pool.Query(ctx, `
			WITH ranked AS (
				SELECT id, user_id, COALESCE(sign_label, '') AS sign_label, COALESCE(dominant_hand, 'right') AS dominant_hand,
				       COALESCE(media_type, 'image') AS media_type, image_url, thumbnail_url, COALESCE(duration_ms, 0) AS duration_ms,
				       status::text AS status, rejection_reason, created_at, COALESCE(updated_at, created_at) AS updated_at,
				       ROW_NUMBER() OVER (PARTITION BY user_id ORDER BY created_at DESC) AS rn
				FROM submissions
				WHERE user_id = ANY($1::uuid[]) AND status = 'irrelevant'
			)
			SELECT id, user_id, sign_label, dominant_hand, media_type, image_url, thumbnail_url, duration_ms, status, rejection_reason, created_at, updated_at
			FROM ranked
			WHERE rn <= 4
			ORDER BY user_id, created_at DESC;
		`, sampleUserIDs)
		if subErr == nil {
			samplesByUser := make(map[string][]models.Submission)
			for subRows.Next() {
				var s models.Submission
				var st string
				if scanErr := subRows.Scan(&s.ID, &s.UserID, &s.SignLabel, &s.DominantHand, &s.MediaType, &s.ImageURL, &s.ThumbnailURL, &s.DurationMs, &st, &s.RejectionReason, &s.CreatedAt, &s.UpdatedAt); scanErr == nil {
					s.Status = models.SubmissionStatus(st)
					samplesByUser[s.UserID] = append(samplesByUser[s.UserID], s)
				}
			}
			subRows.Close()
			for i := range list {
				if subs, ok := samplesByUser[list[i].ID]; ok {
					list[i].SampleSubmissions = subs
				}
			}
		}
	}

	if list == nil {
		list = []models.AdminUserModerationItem{}
	}
	return list, nil
}

// ModerateUser yöneticinin doğrudan müdahale (Admin Overrule) kararını uygular
func (r *AdminRepository) ModerateUser(ctx context.Context, userID string, action string, reason string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	switch action {
	case "forgive":
		// Banı kaldır, puanı 50'ye sıfırla, oyları temizle (yalnızca katılımcı hesapları)
		cmd, err := tx.Exec(ctx, `
			UPDATE users
			SET blacklist_status = 'none',
			    is_active = true,
			    reputation_score = 50.00,
			    blacklisted_reason = NULL,
			    updated_at = NOW()
			WHERE id = $1 AND role = 'contributor';
		`, userID)
		if err != nil {
			return err
		}
		if cmd.RowsAffected() == 0 {
			return errors.New("yalnızca katılımcı hesapları üzerinde moderasyon işlemi uygulanabilir")
		}
		_, _ = tx.Exec(ctx, `DELETE FROM blacklist_votes WHERE user_id = $1;`, userID)

	case "ban":
		if strings.TrimSpace(reason) == "" {
			reason = "Yönetici kararıyla (Admin Overrule) kalıcı olarak engellendi"
		}
		cmd, err := tx.Exec(ctx, `
			UPDATE users
			SET blacklist_status = 'banned',
			    is_active = false,
			    blacklisted_reason = $2,
			    assigned_referee_id = NULL,
			    claimed_at = NULL,
			    updated_at = NOW()
			WHERE id = $1 AND role = 'contributor';
		`, userID, reason)
		if err != nil {
			return err
		}
		if cmd.RowsAffected() == 0 {
			return errors.New("yalnızca katılımcı hesapları engellenebilir")
		}

	case "reset_score":
		cmd, err := tx.Exec(ctx, `
			UPDATE users
			SET reputation_score = 50.00,
			    updated_at = NOW()
			WHERE id = $1 AND role = 'contributor';
		`, userID)
		if err != nil {
			return err
		}
		if cmd.RowsAffected() == 0 {
			return errors.New("yalnızca katılımcı hesaplarının puanı sıfırlanabilir")
		}

	case "in_review":
		if strings.TrimSpace(reason) == "" {
			reason = "Yönetici tarafından jüri incelemesine sevk edildi"
		}
		cmd, err := tx.Exec(ctx, `
			UPDATE users
			SET blacklist_status = 'in_review',
			    blacklisted_reason = $2,
			    updated_at = NOW()
			WHERE id = $1 AND role = 'contributor';
		`, userID, reason)
		if err != nil {
			return err
		}
		if cmd.RowsAffected() == 0 {
			return errors.New("yalnızca katılımcı hesapları jüri incelemesine sevk edilebilir")
		}

	default:
		return fmt.Errorf("geçersiz moderasyon işlemi: %s", action)
	}

	return tx.Commit(ctx)
}

// GetDataPool 5. Sekme (Veri Havuzu & Kalıcı Arşiv Paketleri):
// Etiket paketlerini (arşiv sayısı + yeni gelen onaylı sayısı ile) ve seçili paketin içindeki
// henüz arşive kaydedilmemiş (`status = 'approved' AND is_archived = false`) yeni fotoğrafları getirir.
// Kalıcı kaydedilmiş fotoğraflar arayüzü şişirmemek için ekrana basılmaz, sadece arşiv sayacında görünür.
func (r *AdminRepository) GetDataPool(ctx context.Context, signLabel, filterMode, dominantHand, refereeID string, limit int) (*models.AdminDataPoolResponse, error) {
	if limit <= 0 || limit > 300 {
		limit = 100
	}

	progressList, _ := r.GetSignProgressList(ctx, filterMode, "", 200)

	var totalArchived, totalIncoming int
	_ = r.pool.QueryRow(ctx, `
		SELECT 
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = true),
			COUNT(*) FILTER (WHERE status = 'approved' AND COALESCE(is_archived, false) = false)
		FROM submissions;
	`).Scan(&totalArchived, &totalIncoming)

	// Yalnızca uzmanın onayladığı ve henüz kalıcı arşive kaydedilmemiş (is_archived = false) yeni gelen fotoğraf/videoları getir
	query := `
	SELECT 
		s.id,
		s.user_id,
		COALESCE(u.full_name, ''),
		s.batch_id::text,
		COALESCE(s.sign_label, ''),
		COALESCE(s.dominant_hand, 'right'),
		COALESCE(s.media_type, 'image'),
		s.image_url,
		s.thumbnail_url,
		COALESCE(s.duration_ms, 0),
		s.status::text,
		s.ai_validation_result,
		COALESCE(s.is_archived, false),
		s.archived_at,
		s.created_at,
		COALESCE(s.updated_at, s.created_at),
		s.referee_id::text,
		ref.full_name
	FROM submissions s
	LEFT JOIN users u ON u.id = s.user_id
	LEFT JOIN users ref ON ref.id = s.referee_id
	WHERE s.status = 'approved'
	  AND COALESCE(s.is_archived, false) = false
	  AND ($1 = '' OR UPPER(TRIM(s.sign_label)) = UPPER(TRIM($1)))
	  AND ($2 = '' OR $2 = 'all' OR COALESCE(s.dominant_hand, 'right') = $2)
	  AND ($3 = '' OR $3 = 'all' OR s.referee_id::text = $3)
	ORDER BY s.created_at DESC
	LIMIT $4;
	`

	rows, err := r.pool.Query(ctx, query, strings.TrimSpace(signLabel), strings.TrimSpace(dominantHand), strings.TrimSpace(refereeID), limit)
	if err != nil {
		return nil, fmt.Errorf("veri havuzu sorgulanamadı: %w", err)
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
			&s.UserFullName,
			&s.BatchID,
			&s.SignLabel,
			&s.DominantHand,
			&s.MediaType,
			&s.ImageURL,
			&s.ThumbnailURL,
			&s.DurationMs,
			&statusStr,
			&aiJSON,
			&s.IsArchived,
			&s.ArchivedAt,
			&s.CreatedAt,
			&s.UpdatedAt,
			&s.RefereeID,
			&s.RefereeFullName,
		); err != nil {
			return nil, err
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
	if subs == nil {
		subs = []models.Submission{}
	}

	return &models.AdminDataPoolResponse{
		SignProgress:       progressList,
		Submissions:        subs,
		TotalArchivedCount: totalArchived,
		TotalIncomingCount: totalIncoming,
		TotalCount:         len(subs),
	}, nil
}

// ArchiveSignPackage uzmanın onayladığı yeni fotoğrafları paket halinde kalıcı arşive (is_archived = true) kaydeder.
// Kaydedilen fotoğraflar adminin gelen klasöründen kalkar ve o etiketin kalıcı arşiv sayısına (örn: 100 + 10 = 110) eklenir.
func (r *AdminRepository) ArchiveSignPackage(ctx context.Context, signLabel string) (int64, error) {
	trimmed := strings.TrimSpace(signLabel)
	var query string
	var args []interface{}

	if trimmed == "" || strings.EqualFold(trimmed, "ALL") {
		query = `
		UPDATE submissions
		SET is_archived = true,
		    archived_at = NOW(),
		    updated_at = NOW()
		WHERE status = 'approved'
		  AND COALESCE(is_archived, false) = false;
		`
	} else {
		query = `
		UPDATE submissions
		SET is_archived = true,
		    archived_at = NOW(),
		    updated_at = NOW()
		WHERE UPPER(TRIM(sign_label)) = UPPER(TRIM($1))
		  AND status = 'approved'
		  AND COALESCE(is_archived, false) = false;
		`
		args = append(args, trimmed)
	}

	cmd, err := r.pool.Exec(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("paket kalıcı arşive kaydedilemedi: %w", err)
	}
	return cmd.RowsAffected(), nil
}

// AdminReviewSubmission (geriye uyumluluk)
func (r *AdminRepository) AdminReviewSubmission(ctx context.Context, submissionID, adminID, decision, note string) (*models.Submission, error) {
	return nil, errors.New("onaylama/reddetme işlemi uzmanlar tarafından yapılmaktadır")
}

// GetSubmissionsForExport dışa aktarma (CSV / ZIP) için kalıcı arşivdeki (veya onaylanmış) tüm verileri getirir
func (r *AdminRepository) GetSubmissionsForExport(ctx context.Context, signLabel, status, dominantHand string) ([]models.Submission, error) {
	// Varsayılan olarak kalıcı arşive kaydedilmiş ('archived') verileri indir; eğer henüz hiç arşivlenmiş yoksa onaylıları indir
	query := `
	SELECT 
		s.id,
		s.user_id,
		COALESCE(u.full_name, ''),
		COALESCE(s.sign_label, ''),
		COALESCE(s.dominant_hand, 'right'),
		COALESCE(s.media_type, 'image'),
		s.image_url,
		s.thumbnail_url,
		COALESCE(s.duration_ms, 0),
		s.status::text,
		s.ai_validation_result,
		COALESCE(s.is_archived, false),
		s.archived_at,
		s.created_at,
		COALESCE(ref.full_name, '')
	FROM submissions s
	LEFT JOIN users u ON u.id = s.user_id
	LEFT JOIN users ref ON ref.id = s.referee_id
	WHERE s.status = 'approved'
	  AND ($1 = '' OR UPPER(TRIM(s.sign_label)) = UPPER(TRIM($1)))
	  AND ($2 != 'archived_only' OR COALESCE(s.is_archived, false) = true)
	  AND ($3 = '' OR $3 = 'all' OR COALESCE(s.dominant_hand, 'right') = $3)
	ORDER BY s.sign_label ASC, s.created_at DESC;
	`

	rows, err := r.pool.Query(ctx, query, strings.TrimSpace(signLabel), strings.TrimSpace(status), strings.TrimSpace(dominantHand))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Submission
	for rows.Next() {
		var s models.Submission
		var statusStr string
		var aiJSON []byte
		var refName string
		if err := rows.Scan(
			&s.ID,
			&s.UserID,
			&s.UserFullName,
			&s.SignLabel,
			&s.DominantHand,
			&s.MediaType,
			&s.ImageURL,
			&s.ThumbnailURL,
			&s.DurationMs,
			&statusStr,
			&aiJSON,
			&s.IsArchived,
			&s.ArchivedAt,
			&s.CreatedAt,
			&refName,
		); err != nil {
			return nil, err
		}
		s.Status = models.SubmissionStatus(statusStr)
		if refName != "" {
			s.RefereeFullName = &refName
		}
		if len(aiJSON) > 0 {
			var aiRes models.AIValidationResult
			if err := json.Unmarshal(aiJSON, &aiRes); err == nil {
				s.AIValidationResult = &aiRes
			}
		}
		list = append(list, s)
	}
	return list, nil
}
