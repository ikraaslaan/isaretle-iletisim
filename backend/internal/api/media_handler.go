package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/security"
	"isaretle-iletisim/backend/internal/storage"
)

// MediaHandler yerel medya sunumu ve Cloudflare R2 Presigned PUT URL üretimini yönetir
type MediaHandler struct {
	localStorage  *storage.FileStorage
	activeStorage storage.MediaStorage
	consentStore  ConsentStore
	jwtSecret     string
}

// NewMediaHandler yeni bir MediaHandler oluşturur
func NewMediaHandler(localStorage *storage.FileStorage, activeStorage storage.MediaStorage, consentStore ConsentStore, jwtSecret string) *MediaHandler {
	return &MediaHandler{
		localStorage:  localStorage,
		activeStorage: activeStorage,
		consentStore:  consentStore,
		jwtSecret:     jwtSecret,
	}
}

// ServeMedia GET /uploads/... isteklerini imza + path-traversal kontrolüyle sunar (dizin listelemesi kapalıdır)
func (h *MediaHandler) ServeMedia(w http.ResponseWriter, r *http.Request) {
	exp := r.URL.Query().Get("exp")
	sig := r.URL.Query().Get("sig")

	if !security.VerifyMediaSignature(r.URL.Path, exp, sig, h.jwtSecret) {
		writeError(w, http.StatusForbidden, "Medya erişim imzası geçersiz veya süresi dolmuş.")
		return
	}
	if h.localStorage == nil {
		writeError(w, http.StatusNotFound, "Yerel medya depolaması etkin değil.")
		return
	}

	safePath, err := h.localStorage.ResolveSafePath(r.URL.Path)
	if err != nil {
		writeError(w, http.StatusForbidden, "Geçersiz medya yolu.")
		return
	}

	info, err := os.Stat(safePath)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "Medya dosyası bulunamadı.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Medya dosyası okunamadı.")
		return
	}

	// Dizin listelemesine kesinlikle izin verme
	if info.IsDir() {
		writeError(w, http.StatusForbidden, "Dizin listelemesi kapalıdır.")
		return
	}

	f, err := os.Open(safePath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Medya dosyası açılamadı.")
		return
	}
	defer f.Close()

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Disposition", "inline")

	// http.ServeContent, video oynatma ve sarma için HTTP Range isteklerini otomatik destekler
	http.ServeContent(w, r, filepath.Base(safePath), info.ModTime(), f)
}

// PresignUpload Cloudflare R2 etkinse istemciye 5 dakikalık doğrudan yükleme (Presigned PUT) bağlantısı üretir
// POST /api/media/presign-upload
func (h *MediaHandler) PresignUpload(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	if h.consentStore != nil {
		accepted, _, err := h.consentStore.HasAcceptedConsent(
			r.Context(),
			claims.UserID,
			models.ConsentTypeKVKKBiometric,
			models.CurrentKVKKConsentVersion,
		)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "KVKK onay durumu doğrulanamadı.")
			return
		}
		if !accepted {
			writeError(w, http.StatusForbidden, "Yükleme bağlantısı alabilmek için önce KVKK Açık Rıza onayını vermeniz gerekmektedir.")
			return
		}
	}

	if h.activeStorage == nil {
		writeError(w, http.StatusServiceUnavailable, "Depolama sürücüsü kullanılamıyor.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		MediaType   string `json:"media_type"`
		ContentType string `json:"content_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	uploadURL, mediaRef, err := h.activeStorage.PresignUploadURL(r.Context(), req.MediaType, req.ContentType, 5*time.Minute)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"driver":             h.activeStorage.Driver(),
		"upload_url":         uploadURL,
		"media_ref":          mediaRef,
		"expires_in_seconds": 300,
	})
}

func signSubmissionMedia(sub *models.Submission, mediaStorage storage.MediaStorage, fallbackSecret string) {
	if sub == nil {
		return
	}
	sign := func(ref string) string {
		if ref == "" {
			return ref
		}
		if mediaStorage != nil {
			return mediaStorage.SignReadURL(ref, security.DefaultMediaURLTTL)
		}
		return security.SignMediaURL(ref, fallbackSecret, security.DefaultMediaURLTTL)
	}

	if sub.ImageURL != "" {
		sub.ImageURL = sign(sub.ImageURL)
	}
	if sub.ThumbnailURL != nil && *sub.ThumbnailURL != "" {
		signedThumb := sign(*sub.ThumbnailURL)
		sub.ThumbnailURL = &signedThumb
	}
}

func signSubmissionsMedia(subs []models.Submission, mediaStorage storage.MediaStorage, fallbackSecret string) {
	for i := range subs {
		signSubmissionMedia(&subs[i], mediaStorage, fallbackSecret)
	}
}
