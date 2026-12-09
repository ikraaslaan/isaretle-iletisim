package api

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/services"
	"isaretle-iletisim/backend/internal/storage"
)

// AdminHandler yönetici HTTP işlemlerini yönetir
type AdminHandler struct {
	adminService *services.AdminService
	storage      storage.MediaStorage
	mediaSecret  string
}

// NewAdminHandler yeni bir AdminHandler oluşturur
func NewAdminHandler(adminService *services.AdminService, mediaStorage storage.MediaStorage, mediaSecret string) *AdminHandler {
	return &AdminHandler{
		adminService: adminService,
		storage:      mediaStorage,
		mediaSecret:  mediaSecret,
	}
}

// GetOverview 1. Sekme (Genel Bakış) istatistiklerini döner (GET /api/admin/overview)
func (h *AdminHandler) GetOverview(w http.ResponseWriter, r *http.Request) {
	resp, err := h.adminService.GetOverview(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetWords 2. Sekme (Kelime & Görev Yönetimi) listesini döner (GET /api/admin/words)
func (h *AdminHandler) GetWords(w http.ResponseWriter, r *http.Request) {
	filterMode := r.URL.Query().Get("filter")
	query := r.URL.Query().Get("q")
	letter := r.URL.Query().Get("letter")
	limit := 100
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	items, total, err := h.adminService.GetWordsForAdmin(r.Context(), filterMode, query, letter, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items": items,
		"total": total,
	})
}

// UpdateWordSetting 2. Sekmede kelimenin kota, pasiflik ve acil görev durumunu günceller (PUT /api/admin/words)
func (h *AdminHandler) UpdateWordSetting(w http.ResponseWriter, r *http.Request) {
	var req models.UpdateSignSettingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	item, err := h.adminService.UpdateWordSetting(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, item)
}

// CreateReferee 3. Sekme: Yönetici tarafından yeni uzman hesabı oluşturur (POST /api/admin/referees)
func (h *AdminHandler) CreateReferee(w http.ResponseWriter, r *http.Request) {
	var req models.CreateRefereeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi (JSON bekleniyor).")
		return
	}

	resp, err := h.adminService.CreateReferee(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, resp)
}

// ListReferees 3. Sekme: Sistemdeki uzmanları performans, bias ve zimmetleriyle listeler (GET /api/admin/referees)
func (h *AdminHandler) ListReferees(w http.ResponseWriter, r *http.Request) {
	resp, err := h.adminService.ListReferees(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

// UpdateRefereeStatus 3. Sekme: Uzman yetkisini dondurur veya aktifleştirir (PATCH /api/admin/referees/{id}/status)
func (h *AdminHandler) UpdateRefereeStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "Uzman ID belirtilmedi.")
		return
	}

	var req models.UpdateRefereeStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	if err := h.adminService.UpdateRefereeStatus(r.Context(), id, req.IsActive); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Uzman yetki durumu güncellendi."})
}

// ForceUnlockBatch 3. Sekme: Takılı kalan paket zimmetini zorla çözer (POST /api/admin/batches/{userId}/unlock)
func (h *AdminHandler) ForceUnlockBatch(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userId")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "Katılımcı ID belirtilmedi.")
		return
	}

	if err := h.adminService.ForceUnlockBatch(r.Context(), userID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Paket kilidi çözüldü ve genel havuza aktarıldı."})
}

// ForceUnlockOverdueBatches 3. Sekme: 72 saati aşan tüm zimmet kilitlerini topluca çözer (POST /api/admin/batches/unlock-overdue)
func (h *AdminHandler) ForceUnlockOverdueBatches(w http.ResponseWriter, r *http.Request) {
	count, err := h.adminService.ForceUnlockAllOverdue(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"unlocked_count": count,
		"message":        fmt.Sprintf("%d adet süresi dolmuş paket kilidi çözüldü.", count),
	})
}

// GetUsersForModeration 4. Sekme (Kullanıcılar & Moderasyon) listesini döner (GET /api/admin/users)
func (h *AdminHandler) GetUsersForModeration(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("filter")
	search := r.URL.Query().Get("q")

	users, settings, err := h.adminService.GetUsersForModeration(r.Context(), filter, search)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	for i := range users {
		signSubmissionsMedia(users[i].SampleSubmissions, h.storage, h.mediaSecret)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"users":    users,
		"settings": settings,
	})
}

// ModerateUser 4. Sekme: Yöneticinin doğrudan müdahale (Admin Overrule) kararını uygular (POST /api/admin/users/{id}/moderate)
func (h *AdminHandler) ModerateUser(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "Kullanıcı ID belirtilmedi.")
		return
	}

	var req models.AdminModerateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	if err := h.adminService.ModerateUser(r.Context(), userID, req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Moderasyon işlemi başarıyla uygulandı."})
}

// UpdateSystemSettings 4. Sekme: Dinamik jüri motoru ve sistem kota ayarlarını günceller (PUT /api/admin/settings)
func (h *AdminHandler) UpdateSystemSettings(w http.ResponseWriter, r *http.Request) {
	var req models.UpdateJurySettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	settings, err := h.adminService.UpdateSystemSettings(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, settings)
}

// GetDataPool 5. Sekme (Veri Havuzu & Kalıcı Arşiv Paketleri) verilerini döner (GET /api/admin/datapool)
func (h *AdminHandler) GetDataPool(w http.ResponseWriter, r *http.Request) {
	signLabel := r.URL.Query().Get("sign_label")
	filterMode := r.URL.Query().Get("filter")
	if filterMode == "" {
		filterMode = "active_data"
	}
	dominantHand := r.URL.Query().Get("dominant_hand")
	refereeID := r.URL.Query().Get("referee_id")

	limit := 100
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	resp, err := h.adminService.GetDataPool(r.Context(), signLabel, filterMode, dominantHand, refereeID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if resp != nil {
		signSubmissionsMedia(resp.Submissions, h.storage, h.mediaSecret)
	}

	writeJSON(w, http.StatusOK, resp)
}

// ArchiveSignPackage 5. Sekme: Uzmanın onayladığı fotoğrafları paket halinde kalıcı arşive kaydeder (POST /api/admin/datapool/archive)
func (h *AdminHandler) ArchiveSignPackage(w http.ResponseWriter, r *http.Request) {
	var req models.ArchiveSignPackageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi.")
		return
	}

	archivedCount, err := h.adminService.ArchiveSignPackage(r.Context(), req.SignLabel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	targetText := req.SignLabel
	if strings.TrimSpace(targetText) == "" || strings.EqualFold(targetText, "ALL") {
		targetText = "tüm etiket"
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"archived_count": archivedCount,
		"message":        fmt.Sprintf("%s paketindeki %d adet onaylı fotoğraf kalıcı olarak veri tabanı arşivine kaydedildi.", targetText, archivedCount),
	})
}

// AdminReviewSubmission (geriye uyumluluk)
func (h *AdminHandler) AdminReviewSubmission(w http.ResponseWriter, r *http.Request) {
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

	sub, err := h.adminService.AdminReviewSubmission(r.Context(), submissionID, claims.UserID, req.Decision, req.Note)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	signSubmissionMedia(sub, h.storage, h.mediaSecret)
	writeJSON(w, http.StatusOK, sub)
}

// sanitizeCSVCell Excel formül enjeksiyonuna (CSV Injection) karşı başlangıç karakterlerini güvenli hale getirir
func sanitizeCSVCell(val string) string {
	if val == "" {
		return val
	}
	switch val[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + val
	default:
		return val
	}
}

func buildCSVBytes(subs []models.Submission) ([]byte, error) {
	var buf bytes.Buffer
	// Excel Türkçe karakter uyumu için UTF-8 BOM
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{
		"submission_id",
		"sign_label",
		"media_type",
		"duration_ms",
		"status",
		"dominant_hand",
		"ai_confidence",
		"contributor_id",
		"contributor_name",
		"referee_name",
		"image_url",
		"created_at",
	})

	for _, s := range subs {
		aiConf := ""
		if s.AIValidationResult != nil {
			aiConf = strconv.Itoa(s.AIValidationResult.Confidence)
		}
		refName := ""
		if s.RefereeFullName != nil {
			refName = *s.RefereeFullName
		}
		mediaType := s.MediaType
		if mediaType == "" {
			mediaType = models.MediaTypeImage
		}
		_ = writer.Write([]string{
			sanitizeCSVCell(s.ID),
			sanitizeCSVCell(s.SignLabel),
			sanitizeCSVCell(mediaType),
			strconv.Itoa(s.DurationMs),
			sanitizeCSVCell(string(s.Status)),
			sanitizeCSVCell(s.DominantHand),
			aiConf,
			sanitizeCSVCell(s.UserID),
			sanitizeCSVCell(s.UserFullName),
			sanitizeCSVCell(refName),
			sanitizeCSVCell(s.ImageURL),
			s.CreatedAt.Format(time.RFC3339),
		})
	}
	writer.Flush()
	return buf.Bytes(), writer.Error()
}

func sanitizeFolderName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "BELIRSIZ"
	}
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	return replacer.Replace(trimmed)
}

// ExportDataset 5. Sekme: Verileri CSV veya ham görsellerle birlikte ZIP olarak dışa aktarır (GET /api/admin/export)
func (h *AdminHandler) ExportDataset(w http.ResponseWriter, r *http.Request) {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "csv"
	}
	signLabel := r.URL.Query().Get("sign_label")
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "approved"
	}
	dominantHand := r.URL.Query().Get("dominant_hand")

	subs, err := h.adminService.GetSubmissionsForExport(r.Context(), signLabel, status, dominantHand)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	timestamp := time.Now().Format("20060102_150405")

	if format == "csv" {
		csvBytes, err := buildCSVBytes(subs)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "CSV oluşturulamadı.")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tid_veriseti_%s.csv"`, timestamp))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(csvBytes)
		return
	}

	if format == "zip" {
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tid_veriseti_%s.zip"`, timestamp))
		w.WriteHeader(http.StatusOK)

		zipWriter := zip.NewWriter(w)
		defer zipWriter.Close()

		// 1. metadata.csv ekle
		if csvBytes, err := buildCSVBytes(subs); err == nil {
			if f, err := zipWriter.Create("metadata.csv"); err == nil {
				_, _ = f.Write(csvBytes)
			}
		}

		// 2. metadata.json ekle
		if jsonBytes, err := json.MarshalIndent(subs, "", "  "); err == nil {
			if f, err := zipWriter.Create("metadata.json"); err == nil {
				_, _ = f.Write(jsonBytes)
			}
		}

		// 3. Ham görsel ve videoları ImageFolder/VideoFolder formatında depolama sürücüsünden (yerel veya R2) akışla ekle
		for _, s := range subs {
			if h.storage == nil {
				continue
			}
			mediaStream, ext, streamErr := h.storage.OpenStream(r.Context(), s.ImageURL)
			if streamErr != nil {
				continue
			}

			if ext == "" {
				if s.MediaType == models.MediaTypeVideo {
					ext = ".webm"
				} else {
					ext = ".jpg"
				}
			}
			folder := sanitizeFolderName(s.SignLabel)
			mediaRoot := "images"
			if s.MediaType == models.MediaTypeVideo || ext == ".webm" || ext == ".mp4" || ext == ".mov" {
				mediaRoot = "videos"
			}
			zipEntryPath := fmt.Sprintf("%s/%s/%s_%s%s", mediaRoot, folder, s.DominantHand, s.ID, ext)

			if entryWriter, err := zipWriter.Create(zipEntryPath); err == nil {
				_, _ = io.Copy(entryWriter, mediaStream)
			}
			_ = mediaStream.Close()
		}
		return
	}

	writeError(w, http.StatusBadRequest, "Geçersiz dışa aktarma formatı. 'csv' veya 'zip' kullanınız.")
}
