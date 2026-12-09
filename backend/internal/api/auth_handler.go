package api

import (
	"encoding/json"
	"net/http"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/services"
)

// AuthHandler kimlik doğrulama HTTP isteklerini karşılar
type AuthHandler struct {
	authService  *services.AuthService
	consentStore ConsentStore
}

// NewAuthHandler yeni bir AuthHandler oluşturur
func NewAuthHandler(authService *services.AuthService, consentStore ConsentStore) *AuthHandler {
	return &AuthHandler{
		authService:  authService,
		consentStore: consentStore,
	}
}

// Register yeni kullanıcı kayıt endpoint'i (POST /api/auth/register)
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req models.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi (JSON bekleniyor).")
		return
	}

	resp, err := h.authService.Register(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if h.consentStore != nil && req.KVKKAccepted {
		version := req.KVKKVersion
		if version == "" {
			version = models.CurrentKVKKConsentVersion
		}
		_, _ = h.consentStore.RecordConsent(
			r.Context(),
			resp.User.ID,
			models.ConsentTypeKVKKBiometric,
			version,
			ExtractClientIP(r),
			r.UserAgent(),
		)
	}

	writeJSON(w, http.StatusCreated, resp)
}

// Login kullanıcı ve admin giriş endpoint'i (POST /api/auth/login)
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi (JSON bekleniyor).")
		return
	}

	resp, err := h.authService.Login(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

// Me giriş yapmış kullanıcının kendi profilini döner (GET /api/auth/me)
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	userResp, err := h.authService.GetMe(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, userResp)
}

// writeJSON nesneyi JSON olarak döner
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// writeError standart hata formatında JSON döner
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, models.ErrorResponse{
		Detail: message,
	})
}
