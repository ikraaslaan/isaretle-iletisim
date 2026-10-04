package config

import (
	"bufio"
	"os"
	"strings"
)

// LoadEnv belirtilen .env dosyasını satır satır okur ve ortam değişkenlerine yükler
func LoadEnv(filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		// Dosya yoksa hata dönmeyelim, sistem ortam değişkenleri kullanılabilir
		return nil
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Boş satırları ve yorum satırlarını atla
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// KEY=VALUE ayrımını yap
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		// Tırnak işaretlerini temizle ("değer" veya 'değer')
		value = strings.Trim(value, `"'`)

		// Sistemde önceden tanımlanmamışsa yükle
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}

	return scanner.Err()
}
