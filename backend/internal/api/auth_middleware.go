package api

import (
	"context"
	"net/http"
	"strings"

	"isaretle-iletisim/backend/internal/security"
)

type contextKey string

const userClaimsContextKey contextKey = "userClaims"

// AuthMiddleware gelen istekteki Bearer token'ı doğrular ve kullanıcı bilgilerini context'e ekler
func AuthMiddleware(jwtSecret string, next http.HandlerFunc) http.HandlerFunc {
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
