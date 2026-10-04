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
