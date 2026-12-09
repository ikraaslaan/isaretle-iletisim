package security

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestMediaSignerSignAndVerify(t *testing.T) {
	secret := "super-secret-signing-key-123456"
	raw := "/uploads/videos/sample.webm"

	signed := SignMediaURL(raw, secret, 5*time.Minute)
	if !strings.HasPrefix(signed, raw+"?") {
		t.Fatalf("beklenen imzalı önek yok: %s", signed)
	}

	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatalf("URL ayrıştırılamadı: %v", err)
	}
	exp := parsed.Query().Get("exp")
	sig := parsed.Query().Get("sig")

	if !VerifyMediaSignature(parsed.Path, exp, sig, secret) {
		t.Fatal("geçerli imza doğrulanamadı")
	}
	if VerifyMediaSignature("/uploads/videos/other.webm", exp, sig, secret) {
		t.Fatal("değiştirilmiş dosya yolu kabul edilmemeliydi")
	}
	if VerifyMediaSignature(parsed.Path, exp, sig, "wrong-secret") {
		t.Fatal("yanlış gizli anahtar kabul edilmemeliydi")
	}
	if VerifyMediaSignature(parsed.Path, "1000000000", sig, secret) {
		t.Fatal("süresi dolmuş imza kabul edilmemeliydi")
	}
}
