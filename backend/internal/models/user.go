package models

import "time"

// UserRole kullanıcı yetki rolü tipidir
type UserRole string

const (
	RoleContributor UserRole = "contributor" // Veri yükleyen normal kullanıcı (varsayılan)
	RoleReferee     UserRole = "referee"     // Veri inceleyen uzman (sadece admin atayabilir)
	RoleAdmin       UserRole = "admin"       // Sistem yöneticisi (sabit tanımlı)
)

// User veritabanındaki kullanıcı varlığını temsil eder
type User struct {
	ID                string    `json:"id"`
	Email             string    `json:"email"`
	PasswordHash      string    `json:"-"` // Asla JSON çıktısına dahil edilmez
	FullName          string    `json:"full_name"`
	Role              UserRole  `json:"role"`
	IsActive          bool      `json:"is_active"`
	ReputationScore   float64   `json:"reputation_score"`
	BlacklistStatus   string    `json:"blacklist_status"` // 'none', 'in_review', 'banned'
	BlacklistedReason *string   `json:"blacklisted_reason,omitempty"`
	AssignedRefereeID *string   `json:"assigned_referee_id,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}
