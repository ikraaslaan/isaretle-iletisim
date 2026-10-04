package api

import (
	"net/http"

	"isaretle-iletisim/backend/internal/models"
)

// RequireRole isteği yapan kullanıcının belirli bir role sahip olmasını doğrular
func RequireRole(requiredRole models.UserRole, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims := GetUserClaimsFromContext(r.Context())
		if claims == nil {
			writeError(w, http.StatusUnauthorized, "Oturum bilgisi bulunamadı.")
			return
		}

		if claims.Role != requiredRole {
			writeError(w, http.StatusForbidden, "Bu işlemi yapmaya yetkiniz yok (Yalnızca yöneticiler erişebilir).")
			return
		}

		next(w, r)
	}
}
