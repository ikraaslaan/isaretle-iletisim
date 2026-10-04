package api

import (
	"encoding/json"
	"net/http"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/services"
)

// RefereeHandler hakem işlemleri HTTP uç noktalarını yönetir
type RefereeHandler struct {
	service *services.RefereeService
}

// NewRefereeHandler yeni bir RefereeHandler oluşturur
func NewRefereeHandler(service *services.RefereeService) *RefereeHandler {
	return &RefereeHandler{service: service}
}

// GetPendingBatches incelenmeyi bekleyen kullanıcı paketlerini listeler (GET /api/referee/batches)
func (h *RefereeHandler) GetPendingBatches(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	batches, err := h.service.GetPendingBatches(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if batches == nil {
		batches = []models.ContributorBatchResponse{}
	}

	writeJSON(w, http.StatusOK, batches)
}

// ClaimBatch bir kullanıcının fotoğraflarını hakeme rezerve eder (POST /api/referee/batches/{userId}/claim)
func (h *RefereeHandler) ClaimBatch(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	targetUserID := r.PathValue("userId")
	if targetUserID == "" {
		writeError(w, http.StatusBadRequest, "Kullanıcı ID belirtilmedi.")
		return
	}

	if err := h.service.ClaimBatch(r.Context(), targetUserID, claims.UserID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Kullanıcı fotoğrafları başarıyla size rezerve edildi."})
}

// ReleaseBatch hakemin kullanıcının kilidini kaldırıp havuza bırakmasıdır (POST /api/referee/batches/{userId}/release)
func (h *RefereeHandler) ReleaseBatch(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	targetUserID := r.PathValue("userId")
	if targetUserID == "" {
		writeError(w, http.StatusBadRequest, "Kullanıcı ID belirtilmedi.")
		return
	}

	if err := h.service.ReleaseBatch(r.Context(), targetUserID, claims.UserID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Kullanıcı fotoğrafları havuza geri bırakıldı."})
}

// GetBatchSubmissions hakemin incelediği kullanıcının fotoğraflarını döner (GET /api/referee/batches/{userId}/submissions)
func (h *RefereeHandler) GetBatchSubmissions(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	targetUserID := r.PathValue("userId")
	if targetUserID == "" {
		writeError(w, http.StatusBadRequest, "Kullanıcı ID belirtilmedi.")
		return
	}

	user, subs, err := h.service.GetBatchSubmissions(r.Context(), targetUserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if subs == nil {
		subs = []models.Submission{}
	}

	resp := map[string]interface{}{
		"user":        user,
		"submissions": subs,
	}

	writeJSON(w, http.StatusOK, resp)
}

// ReviewSubmission hakemin fotoğrafı onaylama/red/alakasız kararı vermesidir (POST /api/referee/submissions/{id}/review)
func (h *RefereeHandler) ReviewSubmission(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	submissionID := r.PathValue("id")
	if submissionID == "" {
		writeError(w, http.StatusBadRequest, "Gönderi ID belirtilmedi.")
		return
	}

	var req models.ReviewSubmissionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	sub, newScore, err := h.service.ReviewSubmission(r.Context(), submissionID, claims.UserID, req.Decision, req.Note)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"submission":           sub,
		"new_reputation_score": newScore,
		"message":              "Değerlendirmeniz başarıyla kaydedildi.",
	})
}

// FlagUserAsSpam hakemin kullanıcıyı doğrudan spama sevk etmesidir (POST /api/referee/users/{userId}/spam)
func (h *RefereeHandler) FlagUserAsSpam(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	targetUserID := r.PathValue("userId")
	if targetUserID == "" {
		writeError(w, http.StatusBadRequest, "Kullanıcı ID belirtilmedi.")
		return
	}

	var req models.SpamUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	if err := h.service.FlagUserAsSpam(r.Context(), targetUserID, claims.UserID, req.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Kullanıcı başarıyla kara liste inceleme oylamasına sevk edildi.",
	})
}

// GetBlacklistedUsers oylamadaki kara liste kullanıcılarını listeler (GET /api/referee/blacklist)
func (h *RefereeHandler) GetBlacklistedUsers(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	list, err := h.service.GetBlacklistedUsers(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if list == nil {
		list = []models.BlacklistUserResponse{}
	}

	writeJSON(w, http.StatusOK, list)
}

// VoteBlacklist hakemin kara listedeki bir kullanıcı için oy kullanmasıdır (POST /api/referee/blacklist/{userId}/vote)
func (h *RefereeHandler) VoteBlacklist(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	targetUserID := r.PathValue("userId")
	if targetUserID == "" {
		writeError(w, http.StatusBadRequest, "Kullanıcı ID belirtilmedi.")
		return
	}

	var req models.BlacklistVoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	if err := h.service.VoteBlacklist(r.Context(), targetUserID, claims.UserID, req.Vote, req.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Oyunuz başarıyla kaydedildi.",
	})
}
