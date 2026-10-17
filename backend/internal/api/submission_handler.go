package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/services"
)

// SubmissionHandler fotoğraf yükleme ve listeleme HTTP işlemlerini yönetir
type SubmissionHandler struct {
	service     *services.SubmissionService
	aiService   *services.AIService
	dictService *services.DictionaryService
}

// NewSubmissionHandler yeni bir SubmissionHandler oluşturur
func NewSubmissionHandler(service *services.SubmissionService, aiService *services.AIService, dictService *services.DictionaryService) *SubmissionHandler {
	return &SubmissionHandler{
		service:     service,
		aiService:   aiService,
		dictService: dictService,
	}
}

// SearchDictionary sözlük listesindeki işaret etiketlerini filtreler ve acil/pasif kelime bilgilerini döner (GET /api/dictionary)
func (h *SubmissionHandler) SearchDictionary(w http.ResponseWriter, r *http.Request) {
	if h.dictService == nil {
		writeError(w, http.StatusServiceUnavailable, "Sözlük servisi kullanılamıyor.")
		return
	}

	query := r.URL.Query().Get("q")
	letter := r.URL.Query().Get("letter")
	limit := 100
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	res := h.dictService.Search(query, letter, limit)
	urgentWords, disabledWords, defaultQuota, _ := h.service.GetDictionaryMetaForContributor(r.Context())

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items":          res.Items,
		"total":          res.Total,
		"urgent_words":   urgentWords,
		"disabled_words": disabledWords,
		"default_quota":  defaultQuota,
	})
}

// AICheck fotoğrafı yapay zekaya (Ollama) analiz ettirir (POST /api/submissions/ai-check)
func (h *SubmissionHandler) AICheck(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "Fotoğraf boyutu 10MB'den küçük olmalıdır.")
		return
	}

	signLabel := r.FormValue("sign_label")
	file, _, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Lütfen 'image' alanında bir fotoğraf yükleyiniz.")
		return
	}
	defer file.Close()

	imgBytes, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Fotoğraf verisi okunamadı.")
		return
	}

	result, err := h.aiService.ValidateSignPhoto(r.Context(), signLabel, imgBytes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Yapay zeka analizi başarısız: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// Upload fotoğraf yükleme endpoint'idir (POST /api/submissions)
func (h *SubmissionHandler) Upload(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	// 10 MB sınırıyla form içeriğini oku
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "Fotoğraf boyutu 10MB'den küçük olmalıdır.")
		return
	}

	signLabel := r.FormValue("sign_label")
	dominantHand := r.FormValue("dominant_hand")

	file, header, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Lütfen 'image' alanında bir fotoğraf yükleyiniz.")
		return
	}
	defer file.Close()

	var aiResult *models.AIValidationResult
	aiResultRaw := r.FormValue("ai_result")
	if aiResultRaw != "" {
		var parsed models.AIValidationResult
		if err := json.Unmarshal([]byte(aiResultRaw), &parsed); err == nil {
			aiResult = &parsed
		}
	}

	sub, err := h.service.UploadPhoto(r.Context(), claims.UserID, signLabel, dominantHand, file, header, aiResult)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, sub)
}

// GetMySubmissions kullanıcının yüklemelerini döner (GET /api/submissions/my)
func (h *SubmissionHandler) GetMySubmissions(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	list, err := h.service.GetMySubmissions(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if list == nil {
		list = []models.Submission{}
	}

	writeJSON(w, http.StatusOK, list)
}

// GetStats kullanıcının yükleme istatistiklerini döner (GET /api/submissions/stats)
func (h *SubmissionHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	stats, err := h.service.GetUserStats(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, stats)
}

// ConfirmSubmission kullanıcının düşük yapay zeka puanına rağmen hakeme göndermesini onaylar (POST /api/submissions/{id}/confirm)
func (h *SubmissionHandler) ConfirmSubmission(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "Gönderi ID belirtilmedi.")
		return
	}

	sub, err := h.service.ConfirmSubmission(r.Context(), id, claims.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, sub)
}

// DeleteSubmission kullanıcının henüz onaylanmamış bir gönderisini silmesini sağlar (DELETE /api/submissions/{id})
func (h *SubmissionHandler) DeleteSubmission(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}

	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "Gönderi ID belirtilmedi.")
		return
	}

	if err := h.service.DeleteSubmission(r.Context(), id, claims.UserID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Fotoğraf başarıyla silindi."})
}
