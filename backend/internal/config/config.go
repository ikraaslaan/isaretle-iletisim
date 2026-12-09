package config

import (
	"fmt"
	"os"
	"strings"
)

// Config uygulamanın tüm çalışma parametrelerini tutar
type Config struct {
	Port               string
	Env                string
	JWTSecret          string
	DatabaseURL        string
	OllamaBaseURL      string
	OllamaModel        string
	StorageDriver      string // "local" veya "r2"
	LocalStorageDir    string
	R2AccountID        string
	R2AccessKeyID      string
	R2SecretAccessKey  string
	R2BucketName       string
	FFmpegPath         string
	FFprobePath        string
	CORSAllowedOrigins []string
	SeedDefaultAdmins  bool
}

// IsProduction uygulamanın canlı ortamda çalışıp çalışmadığını döner
func (c *Config) IsProduction() bool {
	env := strings.ToLower(strings.TrimSpace(c.Env))
	return env == "production" || env == "prod"
}

// Load .env dosyasını yükler ve tip güvenli Config nesnesi döner
func Load() (*Config, error) {
	// Önce .env dosyasını dene (varsa yükle)
	_ = LoadEnv(".env")

	port := getEnv("PORT", "8000")
	env := getEnv("ENV", "development")
	jwtSecret := strings.TrimSpace(getEnv("JWT_SECRET", ""))
	dbURL := strings.TrimSpace(getEnv("DATABASE_URL", ""))
	ollamaURL := getEnv("OLLAMA_BASE_URL", "http://localhost:11434")
	ollamaModel := getEnv("OLLAMA_MODEL", "gemma4:12b")
	storageDriver := strings.ToLower(strings.TrimSpace(getEnv("STORAGE_DRIVER", "local")))
	localStorageDir := getEnv("LOCAL_STORAGE_DIR", "./uploads")
	r2AccountID := strings.TrimSpace(getEnv("R2_ACCOUNT_ID", ""))
	r2AccessKeyID := strings.TrimSpace(getEnv("R2_ACCESS_KEY_ID", ""))
	r2SecretAccessKey := strings.TrimSpace(getEnv("R2_SECRET_ACCESS_KEY", ""))
	r2BucketName := strings.TrimSpace(getEnv("R2_BUCKET_NAME", ""))
	ffmpegPath := strings.TrimSpace(getEnv("FFMPEG_PATH", ""))
	ffprobePath := strings.TrimSpace(getEnv("FFPROBE_PATH", ""))
	corsRaw := strings.TrimSpace(getEnv("CORS_ALLOWED_ORIGINS", ""))
	seedAdminsRaw := strings.ToLower(strings.TrimSpace(getEnv("SEED_DEFAULT_ADMINS", "")))

	isProd := strings.ToLower(strings.TrimSpace(env)) == "production" || strings.ToLower(strings.TrimSpace(env)) == "prod"

	// Zorunlu alan kontrolleri
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL ortam değişkeni zorunludur")
	}

	if storageDriver != "local" && storageDriver != "r2" {
		return nil, fmt.Errorf("STORAGE_DRIVER yalnızca 'local' veya 'r2' olabilir (gelen: %s)", storageDriver)
	}
	if storageDriver == "r2" {
		if r2AccountID == "" || r2AccessKeyID == "" || r2SecretAccessKey == "" || r2BucketName == "" {
			return nil, fmt.Errorf("STORAGE_DRIVER=r2 için R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY ve R2_BUCKET_NAME zorunludur")
		}
	}

	if isProd {
		if len(jwtSecret) < 16 || jwtSecret == "default-dev-secret-key-change-in-prod" || jwtSecret == "your-jwt-secret-key" {
			return nil, fmt.Errorf("canlı ortamda (ENV=production) güçlü bir JWT_SECRET (en az 16 karakter) zorunludur")
		}
	} else if jwtSecret == "" {
		jwtSecret = "default-dev-secret-key-change-in-prod"
	}

	var allowedOrigins []string
	if corsRaw != "" {
		for _, origin := range strings.Split(corsRaw, ",") {
			trimmed := strings.TrimRight(strings.TrimSpace(origin), "/")
			if trimmed != "" {
				allowedOrigins = append(allowedOrigins, trimmed)
			}
		}
	} else if !isProd {
		allowedOrigins = []string{
			"http://localhost:5173",
			"http://127.0.0.1:5173",
			"http://localhost:3000",
			"http://127.0.0.1:3000",
		}
	}

	seedAdmins := !isProd
	if seedAdminsRaw == "true" || seedAdminsRaw == "1" {
		seedAdmins = true
	} else if seedAdminsRaw == "false" || seedAdminsRaw == "0" {
		seedAdmins = false
	}

	return &Config{
		Port:               port,
		Env:                env,
		JWTSecret:          jwtSecret,
		DatabaseURL:        dbURL,
		OllamaBaseURL:      ollamaURL,
		OllamaModel:        ollamaModel,
		StorageDriver:      storageDriver,
		LocalStorageDir:    localStorageDir,
		R2AccountID:        r2AccountID,
		R2AccessKeyID:      r2AccessKeyID,
		R2SecretAccessKey:  r2SecretAccessKey,
		R2BucketName:       r2BucketName,
		FFmpegPath:         ffmpegPath,
		FFprobePath:        ffprobePath,
		CORSAllowedOrigins: allowedOrigins,
		SeedDefaultAdmins:  seedAdmins,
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
