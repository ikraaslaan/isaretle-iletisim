package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/security"
)

type memoryConsentStore struct {
	records map[string]*models.ConsentRecord
}

func newMemoryConsentStore() *memoryConsentStore {
	return &memoryConsentStore{records: make(map[string]*models.ConsentRecord)}
}

func (m *memoryConsentStore) key(userID, consentType, version string) string {
	return userID + "|" + consentType + "|" + version
}

func (m *memoryConsentStore) HasAcceptedConsent(_ context.Context, userID, consentType, version string) (bool, *time.Time, error) {
	rec, ok := m.records[m.key(userID, consentType, version)]
	if !ok || !rec.Accepted {
		return false, nil, nil
	}
	t := rec.AcceptedAt
	return true, &t, nil
}

func (m *memoryConsentStore) RecordConsent(_ context.Context, userID, consentType, version, ipAddress, userAgent string) (*models.ConsentRecord, error) {
	k := m.key(userID, consentType, version)
	if existing, ok := m.records[k]; ok {
		return existing, nil
	}
	rec := &models.ConsentRecord{
		ID:             "consent-1",
		UserID:         userID,
		ConsentType:    consentType,
		ConsentVersion: version,
		Accepted:       true,
		IPAddress:      ipAddress,
		UserAgent:      userAgent,
		AcceptedAt:     time.Now(),
	}
	m.records[k] = rec
	return rec, nil
}

func withClaims(req *http.Request, userID string, role models.UserRole) *http.Request {
	claims := &security.JWTClaims{UserID: userID, Role: role}
	return req.WithContext(context.WithValue(req.Context(), userClaimsContextKey, claims))
}

func TestConsentHandlerAcceptAndStatusFlow(t *testing.T) {
	store := newMemoryConsentStore()
	h := NewConsentHandler(store)

	// 1. Başlangıçta onay yok
	rec1 := httptest.NewRecorder()
	req1 := withClaims(httptest.NewRequest(http.MethodGet, "/api/consent/status", nil), "u-1", models.RoleContributor)
	h.GetStatus(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("status 200 olmalıydı, gelen: %d", rec1.Code)
	}
	var st1 models.ConsentStatusResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &st1)
	if st1.Accepted {
		t.Fatal("onaysız kullanıcı accepted=true dönmemeliydi")
	}

	// 2. accepted=false reddedilmeli
	recBad := httptest.NewRecorder()
	reqBad := withClaims(httptest.NewRequest(http.MethodPost, "/api/consent/accept", bytes.NewBufferString(`{"accepted":false}`)), "u-1", models.RoleContributor)
	h.Accept(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("accepted=false 400 dönmeliydi, gelen: %d", recBad.Code)
	}

	// 3. accepted=true IP ve User-Agent ile kaydedilmeli
	recOK := httptest.NewRecorder()
	reqOK := withClaims(httptest.NewRequest(http.MethodPost, "/api/consent/accept", bytes.NewBufferString(`{"accepted":true,"consent_version":"v1.0"}`)), "u-1", models.RoleContributor)
	reqOK.RemoteAddr = "198.51.100.10:5555"
	reqOK.Header.Set("User-Agent", "TestBrowser/1.0")
	h.Accept(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("geçerli onay 200 dönmeliydi, gelen: %d", recOK.Code)
	}

	saved := store.records[store.key("u-1", models.ConsentTypeKVKKBiometric, models.CurrentKVKKConsentVersion)]
	if saved == nil || saved.IPAddress != "198.51.100.10" || saved.UserAgent != "TestBrowser/1.0" {
		t.Fatalf("KVKK denetim kaydı IP/User-Agent eksik: %+v", saved)
	}
}

func TestSubmissionUploadBlockedWithoutKVKKConsent(t *testing.T) {
	store := newMemoryConsentStore()
	sh := NewSubmissionHandler(nil, nil, nil, store, nil, "secret")

	rec := httptest.NewRecorder()
	req := withClaims(httptest.NewRequest(http.MethodPost, "/api/submissions", nil), "u-no-consent", models.RoleContributor)
	sh.Upload(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("KVKK onaysız yükleme 403 dönmeliydi, gelen: %d", rec.Code)
	}
}
