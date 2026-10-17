package models

import "time"

// SubmissionStatus fotoğraf doğrulama durumunu temsil eder
type SubmissionStatus string

const (
	StatusDraft      SubmissionStatus = "draft"      // Pakette taslak - henüz hakeme gönderilmedi
	StatusAIPending  SubmissionStatus = "ai_pending"  // AI analizi bekleniyor (draft içinde)
	StatusPending    SubmissionStatus = "pending"    // Hakem incelemesi bekliyor
	StatusApproved   SubmissionStatus = "approved"   // Hakem tarafından onaylandı
	StatusRejected   SubmissionStatus = "rejected"   // Hakem tarafından reddedildi
	StatusFeedback   SubmissionStatus = "feedback"   // Hakem düzeltme bildirdi
	StatusIrrelevant SubmissionStatus = "irrelevant" // Alakasız görsel (-10 puan)
)


// Submission veritabanındaki fotoğraf yükleme kaydıdır
type Submission struct {
	ID                 string              `json:"id"`
	UserID             string              `json:"user_id"`
	UserFullName       string              `json:"user_full_name,omitempty"`
	BatchID            *string             `json:"batch_id,omitempty"`
	SignLabel          string              `json:"sign_label"`
	DominantHand       string              `json:"dominant_hand"`
	ImageURL           string              `json:"image_url"`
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
