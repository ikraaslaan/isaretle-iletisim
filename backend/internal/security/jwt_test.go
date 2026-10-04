package security

import (
	"testing"
	"time"

	"isaretle-iletisim/backend/internal/models"
)

func TestJWTGenerationAndValidation(t *testing.T) {
	secret := "test-secret-key-1234567890"
	userID := "user-123"
	email := "test@isaretle.org"
	role := models.RoleReferee

	// Token üret
	token, err := GenerateToken(userID, email, role, secret, 1*time.Hour)
	if err != nil {
		t.Fatalf("Token üretilemedi: %v", err)
	}

	if token == "" {
		t.Fatalf("Üretilen token boş olamaz")
	}

	// Geçerli token'ı doğrula
	claims, err := ValidateToken(token, secret)
	if err != nil {
		t.Fatalf("Geçerli token doğrulanamadı: %v", err)
	}

	if claims.UserID != userID || claims.Email != email || claims.Role != role {
		t.Errorf("Claims eşleşmedi: %+v", claims)
	}

	// Yanlış anahtarla doğrulama başarısız olmalıdır
	_, err = ValidateToken(token, "wrong-secret-key")
	if err == nil {
		t.Errorf("Yanlış secret ile doğrulama hata fırlatmalıdır")
	}
}
