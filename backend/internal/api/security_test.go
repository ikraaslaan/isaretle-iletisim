package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/security"
	"isaretle-iletisim/backend/internal/storage"
)

type stubUserAccessChecker struct {
	isActive        bool
	blacklistStatus string
	role            models.UserRole
}

func (s stubUserAccessChecker) GetUserAccessState(_ context.Context, _ string) (bool, string, models.UserRole, error) {
	return s.isActive, s.blacklistStatus, s.role, nil
}

func TestAuthMiddlewareRevokesInactiveAndBannedUsers(t *testing.T) {
	secret := "test-secret-key-1234567890"
	token, err := security.GenerateToken("user-1", "test@example.com", models.RoleReferee, secret, time.Hour)
	if err != nil {
		t.Fatalf("token üretilemedi: %v", err)
	}

	okHandler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}

	cases := []struct {
		name     string
		checker  stubUserAccessChecker
		wantCode int
	}{
		{"aktif kullanıcı 200 dönmeli", stubUserAccessChecker{true, "none", models.RoleReferee}, http.StatusOK},
		{"dondurulmuş uzman 401 dönmeli", stubUserAccessChecker{false, "none", models.RoleReferee}, http.StatusUnauthorized},
		{"banlanmış katılımcı 401 dönmeli", stubUserAccessChecker{true, "banned", models.RoleContributor}, http.StatusUnauthorized},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mw := AuthMiddlewareWithStatusCheck(secret, tc.checker, okHandler)
			req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			mw(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("beklenen %d, gelen %d", tc.wantCode, rec.Code)
			}
		})
	}
}

func TestSecurityMiddlewareStrictCORSAndRateLimit(t *testing.T) {
	limiter := NewRateLimiter(2, time.Minute)
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := SecurityMiddleware([]string{"http://localhost:5173"}, limiter, base)

	// İzinli origin -> CORS başlığı dönmeli
	req1 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req1.Header.Set("Origin", "http://localhost:5173")
	req1.RemoteAddr = "10.0.0.1:1234"
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("izinli origin yansıtılmadı")
	}
	if rec1.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("nosniff güvenlik başlığı eksik")
	}

	// Yabancı origin OPTIONS -> 403 dönmeli ve CORS başlığı vermemeli
	reqBad := httptest.NewRequest(http.MethodOptions, "/api/health", nil)
	reqBad.Header.Set("Origin", "https://evil.example.com")
	reqBad.RemoteAddr = "10.0.0.2:1234"
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Fatalf("yabancı origin OPTIONS 403 olmalıydı, gelen: %d", recBad.Code)
	}
	if recBad.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("yabancı origin için CORS başlığı dönmemeliydi")
	}

	// Rate limit aşımı -> 3. istek 429 dönmeli
	req2 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req2.RemoteAddr = "10.0.0.1:1234"
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("2. istek 200 olmalıydı, gelen: %d", rec2.Code)
	}

	req3 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req3.RemoteAddr = "10.0.0.1:1234"
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("3. istek 429 olmalıydı, gelen: %d", rec3.Code)
	}
}

func TestMediaHandlerRequiresSignatureAndBlocksDirListing(t *testing.T) {
	tmpDir := t.TempDir()
	st, err := storage.NewFileStorage(tmpDir)
	if err != nil {
		t.Fatalf("storage oluşturulamadı: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "demo.jpg"), []byte{0xFF, 0xD8, 0xFF, 0xD9}, 0640); err != nil {
		t.Fatalf("test dosyası yazılamadı: %v", err)
	}

	secret := "media-test-secret-123456"
	mh := NewMediaHandler(st, st, nil, secret)

	// İmzasız erişim 403 dönmeli
	recUnsigned := httptest.NewRecorder()
	mh.ServeMedia(recUnsigned, httptest.NewRequest(http.MethodGet, "/uploads/demo.jpg", nil))
	if recUnsigned.Code != http.StatusForbidden {
		t.Fatalf("imzasız medya erişimi 403 olmalıydı, gelen: %d", recUnsigned.Code)
	}

	// Dizin listelemesi 403 dönmeli
	signedDir := security.SignMediaURL("/uploads/videos", secret, time.Minute)
	recDir := httptest.NewRecorder()
	mh.ServeMedia(recDir, httptest.NewRequest(http.MethodGet, signedDir, nil))
	if recDir.Code != http.StatusForbidden {
		t.Fatalf("dizin listelemesi 403 olmalıydı, gelen: %d", recDir.Code)
	}

	// Geçerli imzalı dosya 200 dönmeli
	signedFile := security.SignMediaURL("/uploads/demo.jpg", secret, time.Minute)
	recOK := httptest.NewRecorder()
	mh.ServeMedia(recOK, httptest.NewRequest(http.MethodGet, signedFile, nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("geçerli imzalı medya 200 olmalıydı, gelen: %d", recOK.Code)
	}
}

func TestSanitizeCSVCell(t *testing.T) {
	if got := sanitizeCSVCell("=CMD|' /C calc'!A0"); got[0] != '\'' {
		t.Fatalf("formül enjeksiyonu kaçışlanmadı: %s", got)
	}
	if got := sanitizeCSVCell("Normal İsim"); got != "Normal İsim" {
		t.Fatalf("normal metin bozuldu: %s", got)
	}
}
