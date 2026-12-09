package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"isaretle-iletisim/backend/internal/models"
)

// ConsentStore KVKK onay kayıtları için soyut depolama arayüzüdür
type ConsentStore interface {
	HasAcceptedConsent(ctx context.Context, userID, consentType, version string) (bool, *time.Time, error)
	RecordConsent(ctx context.Context, userID, consentType, version, ipAddress, userAgent string) (*models.ConsentRecord, error)
}

// ConsentHandler kullanıcının KVKK aydınlatma ve açık rıza onay işlemlerini yönetir
type ConsentHandler struct {
	store ConsentStore
}

// NewConsentHandler yeni bir ConsentHandler oluşturur
func NewConsentHandler(store ConsentStore) *ConsentHandler {
	return &ConsentHandler{store: store}
}

// GetStatus kullanıcının güncel KVKK açık rıza durumunu döner (GET /api/consent/status)
func (h *ConsentHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	accepted, acceptedAt, err := h.store.HasAcceptedConsent(
		r.Context(),
		claims.UserID,
		models.ConsentTypeKVKKBiometric,
		models.CurrentKVKKConsentVersion,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "KVKK onay durumu sorgulanamadı.")
		return
	}

	writeJSON(w, http.StatusOK, models.ConsentStatusResponse{
		Accepted:        accepted,
		ConsentType:     models.ConsentTypeKVKKBiometric,
		RequiredVersion: models.CurrentKVKKConsentVersion,
		AcceptedAt:      acceptedAt,
	})
}

// Accept kullanıcının KVKK açık rıza onayını IP ve tarayıcı bilgisiyle loglar (POST /api/consent/accept)
func (h *ConsentHandler) Accept(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req models.AcceptConsentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}
	if !req.Accepted {
		writeError(w, http.StatusBadRequest, "Devam edebilmek için KVKK Aydınlatma Metni ve Açık Rıza onayını kabul etmelisiniz.")
		return
	}

	version := strings.TrimSpace(req.ConsentVersion)
	if version == "" {
		version = models.CurrentKVKKConsentVersion
	}
	if version != models.CurrentKVKKConsentVersion {
		writeError(w, http.StatusBadRequest, "Güncel KVKK metni sürümü onaylanmalıdır.")
		return
	}

	rec, err := h.store.RecordConsent(
		r.Context(),
		claims.UserID,
		models.ConsentTypeKVKKBiometric,
		version,
		ExtractClientIP(r),
		r.UserAgent(),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "KVKK rıza onayı kaydedilemedi.")
		return
	}

	acceptedAt := rec.AcceptedAt
	writeJSON(w, http.StatusOK, models.ConsentStatusResponse{
		Accepted:        true,
		ConsentType:     rec.ConsentType,
		RequiredVersion: rec.ConsentVersion,
		AcceptedAt:      &acceptedAt,
	})
}
