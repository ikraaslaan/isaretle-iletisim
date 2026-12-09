package models

import "time"

const (
	ConsentTypeKVKKBiometric  = "kvkk_biometric_upload"
	CurrentKVKKConsentVersion = "v1.0"
)

// ConsentRecord kullanıcının KVKK aydınlatma ve açık rıza onayının değişmez denetim kaydıdır
type ConsentRecord struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	ConsentType    string    `json:"consent_type"`
	ConsentVersion string    `json:"consent_version"`
	Accepted       bool      `json:"accepted"`
	IPAddress      string    `json:"ip_address,omitempty"`
	UserAgent      string    `json:"user_agent,omitempty"`
	AcceptedAt     time.Time `json:"accepted_at"`
}

// ConsentStatusResponse kullanıcının güncel KVKK onay durumunu döner
type ConsentStatusResponse struct {
	Accepted        bool       `json:"accepted"`
	ConsentType     string     `json:"consent_type"`
	RequiredVersion string     `json:"required_version"`
	AcceptedAt      *time.Time `json:"accepted_at,omitempty"`
}

// AcceptConsentRequest kullanıcının KVKK açık rıza onay isteğidir
type AcceptConsentRequest struct {
	Accepted       bool   `json:"accepted"`
	ConsentVersion string `json:"consent_version,omitempty"`
}
