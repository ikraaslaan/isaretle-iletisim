package api

import (
	"context"
	"net/http"
	"strings"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/security"
)

type contextKey string

const userClaimsContextKey contextKey = "userClaims"

// UserAccessChecker veritabanından kullanıcının güncel aktiflik ve ban durumunu doğrulamak için kullanılır
type UserAccessChecker interface {
	GetUserAccessState(ctx context.Context, userID string) (isActive bool, blacklistStatus string, role models.UserRole, err error)
}

// AuthMiddleware gelen istekteki Bearer token'ı doğrular ve kullanıcı bilgilerini context'e ekler
func AuthMiddleware(jwtSecret string, next http.HandlerFunc) http.HandlerFunc {
	return AuthMiddlewareWithStatusCheck(jwtSecret, nil, next)
}

// AuthMiddlewareWithStatusCheck JWT doğrulamasına ek olarak kullanıcının veritabanında hala aktif ve engellenmemiş olduğunu kontrol eder
func AuthMiddlewareWithStatusCheck(jwtSecret string, checker UserAccessChecker, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "Yetkilendirme başlığı (Bearer token) eksik veya hatalı.")
			return
		}

		tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		claims, err := security.ValidateToken(tokenString, jwtSecret)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Geçersiz veya süresi dolmuş token.")
			return
		}

		if checker != nil {
			isActive, blacklistStatus, dbRole, err := checker.GetUserAccessState(r.Context(), claims.UserID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "Oturum durumu doğrulanamadı.")
				return
			}
			if !isActive || blacklistStatus == "banned" || dbRole == "" {
				writeError(w, http.StatusUnauthorized, "Kullanıcı hesabınız askıya alınmış, engellenmiş veya geçersizdir.")
				return
			}
			claims.Role = dbRole
		}

		ctx := context.WithValue(r.Context(), userClaimsContextKey, claims)
		next(w, r.WithContext(ctx))
	}
}

// GetUserClaimsFromContext istek bağlamından (context) kullanıcı oturum haklarını döner
func GetUserClaimsFromContext(ctx context.Context) *security.JWTClaims {
	claims, ok := ctx.Value(userClaimsContextKey).(*security.JWTClaims)
	if !ok {
		return nil
	}
	return claims
}
