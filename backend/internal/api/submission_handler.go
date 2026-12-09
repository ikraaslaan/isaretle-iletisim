package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/services"
	"isaretle-iletisim/backend/internal/storage"
)

// SubmissionHandler fotoğraf yükleme ve listeleme HTTP işlemlerini yönetir
type SubmissionHandler struct {
	service      *services.SubmissionService
	aiService    *services.AIService
	dictService  *services.DictionaryService
	consentStore ConsentStore
	storage      storage.MediaStorage
	mediaSecret  string
}

// NewSubmissionHandler yeni bir SubmissionHandler oluşturur
func NewSubmissionHandler(service *services.SubmissionService, aiService *services.AIService, dictService *services.DictionaryService, consentStore ConsentStore, mediaStorage storage.MediaStorage, mediaSecret string) *SubmissionHandler {
	return &SubmissionHandler{
		service:      service,
		aiService:    aiService,
		dictService:  dictService,
		consentStore: consentStore,
		storage:      mediaStorage,
		mediaSecret:  mediaSecret,
	}
}

func (h *SubmissionHandler) ensureKVKKConsent(w http.ResponseWriter, r *http.Request, userID string) bool {
	if h.consentStore == nil {
		return true
	}
	accepted, _, err := h.consentStore.HasAcceptedConsent(
		r.Context(),
		userID,
		models.ConsentTypeKVKKBiometric,
		models.CurrentKVKKConsentVersion,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "KVKK onay durumu doğrulanamadı.")
		return false
	}
	if !accepted {
		writeError(w, http.StatusForbidden, "Veri yükleyebilmek için önce KVKK Aydınlatma Metni ve Açık Rıza onayını vermeniz gerekmektedir.")
		return false
	}
	return true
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
	if !h.ensureKVKKConsent(w, r, claims.UserID) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 11<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "Fotoğraf boyutu 10MB'den küçük olmalıdır.")
		return
	}

	signLabel := r.FormValue("sign_label")
	file, _, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Lütfen 'image' alanında bir fotoğraf yükleyiniz.")
		return
	}
	defer file.Close()

	imgBytes, err := io.ReadAll(io.LimitReader(file, storage.MaxImageBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Fotoğraf verisi okunamadı.")
		return
	}
	if int64(len(imgBytes)) > storage.MaxImageBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "Fotoğraf boyutu 10MB'den küçük olmalıdır.")
		return
	}
	if _, err := storage.ValidateImageMagicBytes(imgBytes); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.aiService.ValidateSignPhoto(r.Context(), signLabel, imgBytes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Yapay zeka analizi başarısız: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// Upload fotoğraf veya video yükleme endpoint'idir (POST /api/submissions)
func (h *SubmissionHandler) Upload(w http.ResponseWriter, r *http.Request) {
	claims := GetUserClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
		return
	}
	if !h.ensureKVKKConsent(w, r, claims.UserID) {
		return
	}

	// Toplam istek gövdesini 28 MB ile sınırla (20 MB video + kapak + 3 AI karesi)
	r.Body = http.MaxBytesReader(w, r.Body, 28<<20)
	if err := r.ParseMultipartForm(25 << 20); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "Toplam yükleme boyutu izin verilen sınırı aşıyor.")
		return
	}

	signLabel := r.FormValue("sign_label")
	dominantHand := r.FormValue("dominant_hand")
	mediaType := r.FormValue("media_type")

	// Video yükleme akışı
	if mediaType == models.MediaTypeVideo {
		videoFile, videoHeader, err := r.FormFile("video")
		if err != nil {
			writeError(w, http.StatusBadRequest, "Lütfen 'video' alanında bir video dosyası yükleyiniz.")
			return
		}
		defer videoFile.Close()

		if videoHeader.Size > 20<<20 {
			writeError(w, http.StatusBadRequest, "Video boyutu en fazla 20MB olabilir.")
			return
		}

		durationMs := 0
		if dStr := r.FormValue("duration_ms"); dStr != "" {
			if parsed, err := strconv.Atoi(dStr); err == nil && parsed > 0 {
				durationMs = parsed
			}
		}

		thumbFile, thumbHeader, thumbErr := r.FormFile("thumbnail")
		if thumbErr == nil && thumbFile != nil {
			defer thumbFile.Close()
			if thumbHeader != nil && thumbHeader.Size > storage.MaxThumbnailBytes {
				writeError(w, http.StatusBadRequest, "Kapak görseli boyutu en fazla 5MB olabilir.")
				return
			}
		} else {
			thumbFile = nil
			thumbHeader = nil
		}

		// AI ön kontrolü için istemcinin çıkardığı en fazla 3 örnek kareyi (baş, orta, son) magic bytes doğrulamasıyla belleğe oku
		var aiFrames [][]byte
		if r.MultipartForm != nil {
			for i, fh := range r.MultipartForm.File["ai_frames"] {
				if i >= 3 {
					break
				}
				if fh.Size > 2<<20 {
					continue
				}
				f, openErr := fh.Open()
				if openErr != nil {
					continue
				}
				data, readErr := io.ReadAll(io.LimitReader(f, 2<<20))
				_ = f.Close()
				if readErr == nil && len(data) > 0 {
					if _, magicErr := storage.ValidateImageMagicBytes(data); magicErr == nil {
						aiFrames = append(aiFrames, data)
					}
				}
			}
		}

		sub, err := h.service.UploadVideo(r.Context(), claims.UserID, signLabel, dominantHand, durationMs, videoFile, videoHeader, thumbFile, thumbHeader, aiFrames)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		signSubmissionMedia(sub, h.storage, h.mediaSecret)
		writeJSON(w, http.StatusCreated, sub)
		return
	}

	// Fotoğraf yükleme akışı (mevcut yapı korunur)
	file, header, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Lütfen 'image' alanında bir fotoğraf yükleyiniz.")
		return
	}
	defer file.Close()

	if header.Size > 10<<20 {
		writeError(w, http.StatusBadRequest, "Fotoğraf boyutu 10MB'den küçük olmalıdır.")
		return
	}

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

	signSubmissionMedia(sub, h.storage, h.mediaSecret)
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

	signSubmissionsMedia(list, h.storage, h.mediaSecret)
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

// ConfirmSubmission kullanıcının düşük yapay zeka puanına rağmen uzmana göndermesini onaylar (POST /api/submissions/{id}/confirm)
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

	signSubmissionMedia(sub, h.storage, h.mediaSecret)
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
