package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/security"
)

func TestRequireRole(t *testing.T) {
	dummyHandler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}

	tests := []struct {
		name         string
		role         models.UserRole
		requiredRole models.UserRole
		hasClaims    bool
		expectedCode int
	}{
		{
			name:         "Admin rolü eşleştiğinde 200 dönmeli",
			role:         models.RoleAdmin,
			requiredRole: models.RoleAdmin,
			hasClaims:    true,
			expectedCode: http.StatusOK,
		},
		{
			name:         "Contributor rolü admin endpoint'e eriştiğinde 403 dönmeli",
			role:         models.RoleContributor,
			requiredRole: models.RoleAdmin,
			hasClaims:    true,
			expectedCode: http.StatusForbidden,
		},
		{
			name:         "Oturum bilgisi olmadığında 401 dönmeli",
			hasClaims:    false,
			expectedCode: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			middleware := RequireRole(tt.requiredRole, dummyHandler)

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			if tt.hasClaims {
				claims := &security.JWTClaims{
					UserID: "user-1",
					Role:   tt.role,
				}
				ctx := context.WithValue(req.Context(), userClaimsContextKey, claims)
				req = req.WithContext(ctx)
			}

			rec := httptest.NewRecorder()
			middleware(rec, req)

			if rec.Code != tt.expectedCode {
				t.Errorf("Beklenen durum %d, gelen %d", tt.expectedCode, rec.Code)
			}
		})
	}
}
