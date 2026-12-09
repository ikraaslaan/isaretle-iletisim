package api

import (
	"log"
	"net/http"
	"strconv"
	"strings"
)

// SecurityMiddleware sıkı CORS allowlist, güvenlik HTTP başlıkları ve genel IP hız sınırını uygular
func SecurityMiddleware(allowedOrigins []string, generalLimiter *RateLimiter, next http.Handler) http.Handler {
	originSet := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		trimmed := strings.TrimRight(strings.TrimSpace(o), "/")
		if trimmed != "" {
			originSet[trimmed] = true
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Temel güvenlik başlıkları
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")

		// Sıkı CORS kontrolü (yalnızca izinli origin'lere yanıt verilir)
		origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
		if origin != "" {
			w.Header().Add("Vary", "Origin")
			if originSet[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, Origin, X-Requested-With")
			}
		}

		// Preflight OPTIONS istekleri
		if r.Method == http.MethodOptions {
			if origin != "" && !originSet[origin] {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}

		// Genel IP hız sınırı (medya akışı hariç API istekleri için)
		if generalLimiter != nil && !strings.HasPrefix(r.URL.Path, "/uploads/") {
			allowed, retryAfter := generalLimiter.Allow("global:" + ExtractClientIP(r))
			if !allowed {
				secs := int(retryAfter.Seconds()) + 1
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				writeError(w, http.StatusTooManyRequests, "Çok fazla istek gönderildi. Lütfen kısa süre sonra tekrar deneyiniz.")
				return
			}
		}

		// /uploads/ dışındaki rotalarda sondaki slash'ı temizle (301 yönlendirme döngüsünü önler)
		if r.URL.Path != "/" && !strings.HasPrefix(r.URL.Path, "/uploads/") && strings.HasSuffix(r.URL.Path, "/") {
			r.URL.Path = strings.TrimSuffix(r.URL.Path, "/")
		}

		log.Printf("📥 Gelen İstek: [%s] %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
