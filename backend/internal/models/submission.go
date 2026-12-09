package models

import "time"

// SubmissionStatus fotoğraf doğrulama durumunu temsil eder
type SubmissionStatus string

const (
	StatusDraft      SubmissionStatus = "draft"      // Pakette taslak - henüz uzmana gönderilmedi
	StatusAIPending  SubmissionStatus = "ai_pending"  // AI analizi bekleniyor (draft içinde)
	StatusPending    SubmissionStatus = "pending"    // Uzman incelemesi bekliyor
	StatusApproved   SubmissionStatus = "approved"   // Uzman tarafından onaylandı
	StatusRejected   SubmissionStatus = "rejected"   // Uzman tarafından reddedildi
	StatusFeedback   SubmissionStatus = "feedback"   // Uzman düzeltme bildirdi
	StatusIrrelevant SubmissionStatus = "irrelevant" // Alakasız görsel (-10 puan)
)


const (
	MediaTypeImage = "image"
	MediaTypeVideo = "video"
)

// Submission veritabanındaki fotoğraf veya video yükleme kaydıdır
type Submission struct {
	ID                 string              `json:"id"`
	UserID             string              `json:"user_id"`
	UserFullName       string              `json:"user_full_name,omitempty"`
	BatchID            *string             `json:"batch_id,omitempty"`
	SignLabel          string              `json:"sign_label"`
	DominantHand       string              `json:"dominant_hand"`
	MediaType          string              `json:"media_type"`
	ImageURL           string              `json:"image_url"`
	ThumbnailURL       *string             `json:"thumbnail_url,omitempty"`
	DurationMs         int                 `json:"duration_ms"`
	Status             SubmissionStatus    `json:"status"`
	AIValidationResult *AIValidationResult `json:"ai_validation_result,omitempty"`
	RejectionReason    *string             `json:"rejection_reason,omitempty"`
	RefereeID          *string             `json:"referee_id,omitempty"`
	RefereeFullName    *string             `json:"referee_full_name,omitempty"`
	RefereeDecision    *string             `json:"referee_decision,omitempty"`
	RefereeNote        *string             `json:"referee_note,omitempty"`
	IsArchived         bool                `json:"is_archived"`
	ArchivedAt         *time.Time          `json:"archived_at,omitempty"`
	CreatedAt          time.Time           `json:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at"`
}


// UserStatsResponse kullanıcının yükleme istatistiklerini özetler
type UserStatsResponse struct {
	TotalSubmissions int     `json:"total_submissions"`
	ApprovedCount    int     `json:"approved_count"`
	PendingCount     int     `json:"pending_count"`
	RejectedCount    int     `json:"rejected_count"`
	ReputationScore  float64 `json:"reputation_score"`
	BlacklistStatus  string  `json:"blacklist_status"`
}
