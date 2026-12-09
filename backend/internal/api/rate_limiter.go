package api

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type rateBucket struct {
	count   int
	resetAt time.Time
}

// RateLimiter IP veya kullanıcı anahtarı bazlı sabit pencereli hız sınırlayıcıdır
type RateLimiter struct {
	mu          sync.Mutex
	buckets     map[string]*rateBucket
	limit       int
	window      time.Duration
	lastCleanup time.Time
}

// NewRateLimiter belirtilen pencere süresi için maksimum istek sayısına sahip bir sınırlayıcı oluşturur
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	if limit <= 0 {
		limit = 60
	}
	if window <= 0 {
		window = time.Minute
	}
	return &RateLimiter{
		buckets:     make(map[string]*rateBucket),
		limit:       limit,
		window:      window,
		lastCleanup: time.Now(),
	}
}

// Allow ilgili anahtar için isteğe izin verilip verilmediğini ve kalan bekleme süresini döner
func (rl *RateLimiter) Allow(key string) (bool, time.Duration) {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	// Bellek sızıntısını önlemek için süresi dolmuş kayıtları periyodik temizle
	if now.Sub(rl.lastCleanup) > rl.window*2 && len(rl.buckets) > 128 {
		for k, b := range rl.buckets {
			if now.After(b.resetAt) {
				delete(rl.buckets, k)
			}
		}
		rl.lastCleanup = now
	}

	b, exists := rl.buckets[key]
	if !exists || now.After(b.resetAt) {
		rl.buckets[key] = &rateBucket{
			count:   1,
			resetAt: now.Add(rl.window),
		}
		return true, 0
	}

	if b.count >= rl.limit {
		return false, time.Until(b.resetAt)
	}

	b.count++
	return true, 0
}

// LimitHandler bir HTTP işleyicisini IP (ve oturum varsa kullanıcı) bazlı hız sınırıyla sarar
func (rl *RateLimiter) LimitHandler(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := scope + ":" + ExtractClientIP(r)
		if claims := GetUserClaimsFromContext(r.Context()); claims != nil && claims.UserID != "" {
			key = scope + ":u:" + claims.UserID
		}

		allowed, retryAfter := rl.Allow(key)
		if !allowed {
			secs := int(retryAfter.Seconds()) + 1
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeError(w, http.StatusTooManyRequests, fmt.Sprintf("Çok fazla istek gönderildi. Lütfen %d saniye sonra tekrar deneyiniz.", secs))
			return
		}

		next(w, r)
	}
}

// ExtractClientIP istekten istemci IP adresini güvenli biçimde çıkarır
func ExtractClientIP(r *http.Request) string {
	if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
		return cfIP
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if first := strings.TrimSpace(parts[0]); first != "" {
			return first
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
