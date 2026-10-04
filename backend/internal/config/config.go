package config

import (
	"fmt"
	"os"
)

// Config uygulamanın tüm çalışma parametrelerini tutar
type Config struct {
	Port          string
	Env           string
	JWTSecret     string
	DatabaseURL   string
	OllamaBaseURL string
	OllamaModel   string
}

// Load .env dosyasını yükler ve tip güvenli Config nesnesi döner
func Load() (*Config, error) {
	// Önce .env dosyasını dene (varsa yükle)
	_ = LoadEnv(".env")

	port := getEnv("PORT", "8000")
	env := getEnv("ENV", "development")
	jwtSecret := getEnv("JWT_SECRET", "")
	dbURL := getEnv("DATABASE_URL", "")
	ollamaURL := getEnv("OLLAMA_BASE_URL", "http://localhost:11434")
	ollamaModel := getEnv("OLLAMA_MODEL", "gemma4:12b")

	// Zorunlu alan kontrolleri
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL ortam değişkeni zorunludur")
	}

	if jwtSecret == "" {
		jwtSecret = "default-dev-secret-key-change-in-prod"
	}

	return &Config{
		Port:          port,
		Env:           env,
		JWTSecret:     jwtSecret,
		DatabaseURL:   dbURL,
		OllamaBaseURL: ollamaURL,
		OllamaModel:   ollamaModel,
	}, nil
}

// getEnv ortam değişkenini okur, boşsa varsayılan değeri döner
func getEnv(key, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}
