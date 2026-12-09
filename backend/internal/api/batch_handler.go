package api

import (
	"encoding/json"
	"net/http"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/services"
	"isaretle-iletisim/backend/internal/storage"
)

// BatchHandler kullanıcı paket işlemlerini yönetir
type BatchHandler struct {
	service     *services.SubmissionService
	storage     storage.MediaStorage
	mediaSecret string
}

// NewBatchHandler yeni bir BatchHandler oluşturur
func NewBatchHandler(service *services.SubmissionService, mediaStorage storage.MediaStorage, mediaSecret string) *BatchHandler {
	return &BatchHandler{service: service, storage: mediaStorage, mediaSecret: mediaSecret}
}

// GetCurrentBatch kullanıcının mevcut taslak paketini fotoğraflarıyla döner
// GET /api/submissions/batch/current
func (h *BatchHandler) GetCurrentBatch(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	result, err := h.service.GetCurrentBatch(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if result.Submissions == nil {
		result.Submissions = []models.Submission{}
	}
	signSubmissionsMedia(result.Submissions, h.storage, h.mediaSecret)

	writeJSON(w, http.StatusOK, result)
}

// SubmitBatch kullanıcının taslak paketini uzmana gönderir
// POST /api/submissions/batch/submit
func (h *BatchHandler) SubmitBatch(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	var req struct {
		BatchID string `json:"batch_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BatchID == "" {
		writeError(w, http.StatusBadRequest, "Geçerli bir paket ID belirtilmedi.")
		return
	}

	if err := h.service.SubmitBatch(r.Context(), req.BatchID, claims.UserID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Paket başarıyla uzmana gönderildi. Uzman inceleme sırasına alındı.",
	})
}

// GetUserBatches kullanıcının tüm paketlerini listeler
// GET /api/submissions/batches
func (h *BatchHandler) GetUserBatches(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	batches, err := h.service.GetUserBatches(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if batches == nil {
		batches = []models.SubmissionBatch{}
	}

	writeJSON(w, http.StatusOK, batches)
}

// GetBatchDetails belirli bir paketin içeriğini ve fotoğraflarını döner
// GET /api/submissions/batches/{id}
func (h *BatchHandler) GetBatchDetails(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	batchID := r.PathValue("id")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, "Paket ID belirtilmedi.")
		return
	}

	result, err := h.service.GetBatchByID(r.Context(), batchID, claims.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if result.Submissions == nil {
		result.Submissions = []models.Submission{}
	}
	signSubmissionsMedia(result.Submissions, h.storage, h.mediaSecret)

	writeJSON(w, http.StatusOK, result)
}

