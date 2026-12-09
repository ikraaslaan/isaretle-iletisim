package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DefaultMediaURLTTL imzalı medya bağlantılarının varsayılan geçerlilik süresidir
const DefaultMediaURLTTL = 15 * time.Minute

func computeMediaMAC(cleanPath, expStr, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("media-url-v1|"))
	mac.Write([]byte(cleanPath))
	mac.Write([]byte("|"))
	mac.Write([]byte(expStr))
	return hex.EncodeToString(mac.Sum(nil))
}

// SignMediaURL /uploads/... yolunu kısa ömürlü HMAC imzalı URL'ye dönüştürür
func SignMediaURL(rawPath, secret string, ttl time.Duration) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" || secret == "" {
		return trimmed
	}
	if idx := strings.IndexByte(trimmed, '?'); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	if !strings.HasPrefix(trimmed, "/uploads/") {
		return trimmed
	}
	if ttl <= 0 {
		ttl = DefaultMediaURLTTL
	}

	expStr := strconv.FormatInt(time.Now().Add(ttl).Unix(), 10)
	sig := computeMediaMAC(trimmed, expStr, secret)
	return fmt.Sprintf("%s?exp=%s&sig=%s", trimmed, expStr, sig)
}

// VerifyMediaSignature gelen medya isteğinin imzasını ve geçerlilik süresini doğrular
func VerifyMediaSignature(rawPath, expStr, sig, secret string) bool {
	if rawPath == "" || expStr == "" || sig == "" || secret == "" {
		return false
	}
	cleanPath := strings.TrimSpace(rawPath)
	if idx := strings.IndexByte(cleanPath, '?'); idx >= 0 {
		cleanPath = cleanPath[:idx]
	}
	if !strings.HasPrefix(cleanPath, "/uploads/") {
		return false
	}

	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > expUnix {
		return false
	}

	expected := computeMediaMAC(cleanPath, expStr, secret)
	providedBytes, err1 := hex.DecodeString(sig)
	expectedBytes, err2 := hex.DecodeString(expected)
	if err1 != nil || err2 != nil || len(providedBytes) != len(expectedBytes) {
		return false
	}

	return hmac.Equal(providedBytes, expectedBytes)
}
