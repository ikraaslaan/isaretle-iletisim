package api

import (
	"encoding/json"
	"net/http"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/services"
)

// AdminHandler yönetici HTTP işlemlerini yönetir
type AdminHandler struct {
	adminService *services.AdminService
}

// NewAdminHandler yeni bir AdminHandler oluşturur
func NewAdminHandler(adminService *services.AdminService) *AdminHandler {
	return &AdminHandler{adminService: adminService}
}

// CreateReferee yönetici tarafından yeni hakem hesabı oluşturur (POST /api/admin/referees)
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

// ListReferees sistemdeki hakemleri listeler (GET /api/admin/referees)
func (h *AdminHandler) ListReferees(w http.ResponseWriter, r *http.Request) {
	resp, err := h.adminService.ListReferees(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, resp)
}
