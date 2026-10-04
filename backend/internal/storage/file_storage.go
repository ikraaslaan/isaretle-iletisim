package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FileStorage yerel diskte dosya depolama işlemlerini yönetir
type FileStorage struct {
	baseDir string
}

// NewFileStorage yeni bir FileStorage örneği oluşturur ve hedef dizini garanti eder
func NewFileStorage(baseDir string) (*FileStorage, error) {
	if baseDir == "" {
		baseDir = "./uploads"
	}

	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, fmt.Errorf("yükleme dizini oluşturulamadı: %w", err)
	}

	return &FileStorage{baseDir: baseDir}, nil
}

// SaveImage yüklenen fotoğrafı doğrular ve benzersiz bir isimle diske kaydeder
func (s *FileStorage) SaveImage(file multipart.File, header *multipart.FileHeader) (string, error) {
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
		return "", errors.New("yalnızca JPG, PNG veya WebP formatında fotoğraflar kabul edilir")
	}

	// Benzersiz dosya adı üret (zaman + rastgele 8 bayt)
	randBytes := make([]byte, 8)
	_, _ = rand.Read(randBytes)
	fileName := fmt.Sprintf("%d_%s%s", time.Now().UnixNano(), hex.EncodeToString(randBytes), ext)

	targetPath := filepath.Join(s.baseDir, fileName)

	dest, err := os.Create(targetPath)
	if err != nil {
		return "", fmt.Errorf("hedef dosya oluşturulamadı: %w", err)
	}
	defer dest.Close()

	if _, err := io.Copy(dest, file); err != nil {
		return "", fmt.Errorf("dosya içeriği yazılamadı: %w", err)
	}

	// İstemciye sunulacak göreceli URL yolu
	return fmt.Sprintf("/uploads/%s", fileName), nil
}

// GetLocalPath göreceli URL'den yerel disk dosya yolunu döner
func (s *FileStorage) GetLocalPath(imageURL string) string {
	fileName := filepath.Base(imageURL)
	return filepath.Join(s.baseDir, fileName)
}

// DeleteImage görseli yerel diskten siler
func (s *FileStorage) DeleteImage(imageURL string) error {
	localPath := s.GetLocalPath(imageURL)
	if err := os.Remove(localPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("dosya silinemedi: %w", err)
	}
	return nil
}
