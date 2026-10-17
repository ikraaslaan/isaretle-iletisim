package models

import "time"

// CreateRefereeRequest yöneticinin hakem hesabı oluştururken gönderdiği istek gövdesidir
type CreateRefereeRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
}

// RefereeResponse hakem bilgilerini listeleyen güvenli yanıt nesnesidir
type RefereeResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Role      UserRole  `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// SystemSettings genel sistem ve jüri ayarlarını temsil eder
type SystemSettings struct {
	DefaultSignQuota int       `json:"default_sign_quota"`
	JurySize         int       `json:"jury_size"`
	VoteThreshold    int       `json:"vote_threshold"`
	LockTimeoutHours int       `json:"lock_timeout_hours"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// SignTaskItem bir işaret kelimesinin kota, kalıcı arşiv, yeni gelen onaylı ve görev durumunu temsil eder
type SignTaskItem struct {
	SignLabel             string  `json:"sign_label"`
	ArchivedCount         int     `json:"archived_count"`          // Kalıcı olarak arşive kaydedilmiş veri sayısı (örn: 100 -> 110)
	IncomingApprovedCount int     `json:"incoming_approved_count"` // Hakemin onayladığı, adminin paketi kaydetmesini bekleyen yeni fotoğraflar (örn: +10)
	ApprovedCount         int     `json:"approved_count"`          // Toplam onaylı (Archived + Incoming)
	PendingCount          int     `json:"pending_count"`
	RejectedCount         int     `json:"rejected_count"`
	TotalCount            int     `json:"total_count"`
	TargetQuota           int     `json:"target_quota"`
	ProgressPct           float64 `json:"progress_pct"`
	IsDisabled            bool    `json:"is_disabled"`
	IsQuotaFull           bool    `json:"is_quota_full"`
	IsUrgent              bool    `json:"is_urgent"`
}

// ArchiveSignPackageRequest etiket paketindeki yeni onaylı fotoğrafları kalıcı arşive kaydetme isteğidir
type ArchiveSignPackageRequest struct {
	SignLabel string `json:"sign_label"` // Belirli bir kelime (örn: "ANNE") veya "ALL" (tüm yeni paketler)
}

// UpdateSignSettingRequest kelime görev/kota güncelleme isteğidir
type UpdateSignSettingRequest struct {
	SignLabel   string `json:"sign_label"`
	TargetQuota int    `json:"target_quota"`
	IsDisabled  bool   `json:"is_disabled"`
	IsUrgent    bool   `json:"is_urgent"`
}

// LockedBatchItem hakem üzerinde kilitli olan kullanıcı paketini temsil eder
type LockedBatchItem struct {
	ContributorID   string    `json:"contributor_id"`
	ContributorName string    `json:"contributor_name"`
	RefereeID       string    `json:"referee_id"`
	RefereeName     string    `json:"referee_name"`
	PendingCount    int       `json:"pending_count"`
	ClaimedAt       time.Time `json:"claimed_at"`
	LockedHours     float64   `json:"locked_hours"`
	IsOverdue       bool      `json:"is_overdue"`
}

// RefereePerformanceItem hakem performans, bias (sapma) ve zimmet verilerini içerir
type RefereePerformanceItem struct {
	ID              string            `json:"id"`
	Email           string            `json:"email"`
	FullName        string            `json:"full_name"`
	IsActive        bool              `json:"is_active"`
	CreatedAt       time.Time         `json:"created_at"`
	TotalReviewed   int               `json:"total_reviewed"`
	ApprovedCount   int               `json:"approved_count"`
	RejectedCount   int               `json:"rejected_count"`
	IrrelevantCount int               `json:"irrelevant_count"`
	ApprovalRate    float64           `json:"approval_rate"`
	RejectionRate   float64           `json:"rejection_rate"`
	IrrelevantRate  float64           `json:"irrelevant_rate"`
	BiasStatus      string            `json:"bias_status"` // "normal", "high_approval", "high_rejection", "high_spam", "insufficient_data"
	BiasLabel       string            `json:"bias_label"`
	LockedBatches   []LockedBatchItem `json:"locked_batches"`
}

// UpdateRefereeStatusRequest hakem yetki dondurma / aktifleştirme isteğidir
type UpdateRefereeStatusRequest struct {
	IsActive bool `json:"is_active"`
}

// AdminUserModerationItem katılımcı ve kara liste moderasyon verilerini temsil eder
type AdminUserModerationItem struct {
	ID                string       `json:"id"`
	FullName          string       `json:"full_name"`
	Email             string       `json:"email"`
	Role              UserRole     `json:"role"`
	IsActive          bool         `json:"is_active"`
	ReputationScore   float64      `json:"reputation_score"`
	BlacklistStatus   string       `json:"blacklist_status"` // "none", "in_review", "banned"
	BlacklistedReason string       `json:"blacklisted_reason"`
	ApprovedCount     int          `json:"approved_count"`
	PendingCount      int          `json:"pending_count"`
	RejectedCount     int          `json:"rejected_count"`
	IrrelevantCount   int          `json:"irrelevant_count"`
	BanVotesCount     int          `json:"ban_votes_count"`
	ForgiveVotesCount int          `json:"forgive_votes_count"`
	CreatedAt         time.Time    `json:"created_at"`
	SampleSubmissions []Submission `json:"sample_submissions,omitempty"`
}

// AdminModerateUserRequest yöneticinin doğrudan müdahale (Admin Overrule) isteğidir
type AdminModerateUserRequest struct {
	Action string `json:"action"` // "forgive", "ban", "reset_score", "in_review"
	Reason string `json:"reason,omitempty"`
}

// UpdateJurySettingsRequest dinamik jüri motoru ve sistem ayarları güncelleme isteğidir
type UpdateJurySettingsRequest struct {
	DefaultSignQuota int `json:"default_sign_quota"`
	JurySize         int `json:"jury_size"`
	VoteThreshold    int `json:"vote_threshold"`
	LockTimeoutHours int `json:"lock_timeout_hours"`
}

// AdminOverviewResponse 1. Sekme (Genel Bakış) verilerini özetler
type AdminOverviewResponse struct {
	TotalContributors           int               `json:"total_contributors"`
	ActiveReferees              int               `json:"active_referees"`
	TotalReferees               int               `json:"total_referees"`
	InReviewUsers               int               `json:"in_review_users"`
	BannedUsers                 int               `json:"banned_users"`
	TotalSubmissions            int               `json:"total_submissions"`
	ApprovedSubmissions         int               `json:"approved_submissions"`
	ArchivedSubmissions         int               `json:"archived_submissions"`
	IncomingApprovedSubmissions int               `json:"incoming_approved_submissions"`
	PendingSubmissions          int               `json:"pending_submissions"`
	RejectedSubmissions         int               `json:"rejected_submissions"`
	SpamSubmissions             int               `json:"spam_submissions"`
	DraftSubmissions            int               `json:"draft_submissions"`
	LockedBatchesCount          int               `json:"locked_batches_count"`
	OverdueBatchesCount         int               `json:"overdue_batches_count"`
	UrgentSignsCount            int               `json:"urgent_signs_count"`
	CompletedSignsCount         int               `json:"completed_signs_count"`
	Settings                    SystemSettings    `json:"settings"`
	TopSigns                    []SignTaskItem    `json:"top_signs"`
	UrgentSigns                 []SignTaskItem    `json:"urgent_signs"`
	OverdueBatches              []LockedBatchItem `json:"overdue_batches"`
}

// AdminDataPoolResponse 5. Sekme (Veri Havuzu & Kalıcı Arşiv Paketleri) verilerini döner
type AdminDataPoolResponse struct {
	SignProgress          []SignTaskItem `json:"sign_progress"`
	Submissions           []Submission   `json:"submissions"` // Sadece seçili paketteki henüz arşivlenmemiş yeni onaylı görseller
	TotalArchivedCount    int            `json:"total_archived_count"`
	TotalIncomingCount    int            `json:"total_incoming_count"`
	TotalCount            int            `json:"total_count"`
}
