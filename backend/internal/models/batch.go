package models

import "time"

// BatchStatus paketin durumunu temsil eder
type BatchStatus string

const (
	BatchStatusDraft     BatchStatus = "draft"     // Kullanıcı fotoğraf ekliyor / henüz gönderilmemiş fotoğraflar var
	BatchStatusSubmitted BatchStatus = "submitted" // Uzmana gönderildi
	BatchStatusCompleted BatchStatus = "completed" // Uzman incelemesini tamamladı
)

// SubmissionBatch kullanıcının uzmana göndereceği fotoğraf paketidir
type SubmissionBatch struct {
	ID          string      `json:"id"`
	UserID      string      `json:"user_id"`
	BatchNumber int         `json:"batch_number"`
	Status      BatchStatus `json:"status"`
	PhotoCount  int         `json:"photo_count"`
	DraftCount  int         `json:"draft_count"`
	MaxPhotos   int         `json:"max_photos"`
	CreatedAt   time.Time   `json:"created_at"`
	SubmittedAt *time.Time  `json:"submitted_at,omitempty"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// BatchWithSubmissions paketi ve içindeki fotoğrafları birlikte döner
type BatchWithSubmissions struct {
	Batch       *SubmissionBatch `json:"batch"`
	Submissions []Submission     `json:"submissions"`
}
