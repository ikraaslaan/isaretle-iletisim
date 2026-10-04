package security

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// HashPassword düz metin şifreyi bcrypt ile güvenli bir hash'e dönüştürür
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("şifre hash'leme hatası: %w", err)
	}
	return string(bytes), nil
}

// CheckPassword girilen şifre ile veritabanındaki hash'i karşılaştırır
func CheckPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}
