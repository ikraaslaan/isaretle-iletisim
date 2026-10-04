package models

// AIValidationResult yerel LLM modelinin (Ollama) fotoğraf doğrulama çıktısıdır
type AIValidationResult struct {
	Passed          bool   `json:"passed"`                 // quality_score >= 80 && is_usable ise true
	Confidence      int    `json:"confidence"`             // 0 - 100 arası teknik kalite puanı (quality_score)
	IsHandDetected  bool   `json:"is_hand_detected"`       // El tespit edildi mi
	IsPlausibleSign bool   `json:"is_plausible_sign"`      // İşaret dili jesti olma potansiyeli var mı
	QualityScore    int    `json:"quality_score"`          // 0 - 100 arası teknik kalite puanı
	IsUsable        bool   `json:"is_usable"`              // Veri setine ve hakem onayına girmeye uygun mu
	Reasoning       string `json:"reasoning"`              // Türkçe değerlendirme özeti
	Issues          string `json:"issues,omitempty"`       // Varsa kusurlar (bulanık, karanlık, el kesilmiş vb.)
	Details         string `json:"details,omitempty"`      // Ek detaylar
	ModelUsed       string `json:"model_used,omitempty"`   // Kullanılan model adı (Örn: gemma4:12b)
	UserConfirmed   bool   `json:"user_confirmed,omitempty"` // Düşük puana rağmen kullanıcı tarafından onaylandı mı
}
