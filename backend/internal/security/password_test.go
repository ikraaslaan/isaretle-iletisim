package security

import "testing"

func TestPasswordHashingAndVerification(t *testing.T) {
	password := "Secret123!"

	// Hash oluştur
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Şifre hash'leme başarısız: %v", err)
	}

	if hash == password {
		t.Fatalf("Hash düz şifre ile aynı olamaz")
	}

	// Doğru şifre kontrolü
	if !CheckPassword(password, hash) {
		t.Errorf("Doğru şifre doğrulanmalıdır")
	}

	// Yanlış şifre kontrolü
	if CheckPassword("WrongPassword!", hash) {
		t.Errorf("Yanlış şifre reddedilmelidir")
	}
}
