package models

import "time"

// RegisterRequest normal kullanıcı kayıt isteğidir (rol seçimi dışarıya kapalıdır)
type RegisterRequest struct {
	Email        string `json:"email"`
	Password     string `json:"password"`
	FullName     string `json:"full_name"`
	KVKKAccepted bool   `json:"kvkk_accepted"`
	KVKKVersion  string `json:"kvkk_version,omitempty"`
}

// LoginRequest kullanıcı giriş isteğidir
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// UserResponse şifresiz, güvenli kullanıcı profili çıktısıdır
type UserResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Role      UserRole  `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// AuthResponse başarılı kimlik doğrulama sonrası dönen yanıttır
type AuthResponse struct {
	Token string       `json:"token"`
	User  UserResponse `json:"user"`
}

// ErrorResponse genel API hata yanıt yapısıdır
type ErrorResponse struct {
	Detail string `json:"detail"`
}
