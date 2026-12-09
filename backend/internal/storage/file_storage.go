package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"isaretle-iletisim/backend/internal/security"
)

const (
	MaxImageBytes     = 10 << 20 // 10 MB
	MaxThumbnailBytes = 5 << 20  // 5 MB
	MaxVideoBytes     = 20 << 20 // 20 MB
	MaxImageDimension = 8192     // Piksel bombası (decompression bomb) koruması
	MaxImagePixels    = 33554432 // 32 MP üst sınır
)

// FileStorage yerel diskte güvenli dosya depolama işlemlerini yönetir
type FileStorage struct {
	baseDir    string
	absBaseDir string
	signSecret string
	videoProc  *VideoProcessor
}

// NewFileStorage yeni bir FileStorage örneği oluşturur ve hedef dizinleri garanti eder
func NewFileStorage(baseDir string) (*FileStorage, error) {
	return NewFileStorageWithOptions(baseDir, "", nil)
}

// NewFileStorageWithOptions yerel depolamayı imza anahtarı ve opsiyonel FFmpeg işlemcisiyle oluşturur
func NewFileStorageWithOptions(baseDir, signSecret string, videoProc *VideoProcessor) (*FileStorage, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = "./uploads"
	}

	dirs := []string{
		baseDir,
		filepath.Join(baseDir, "videos"),
		filepath.Join(baseDir, "thumbnails"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0750); err != nil {
			return nil, fmt.Errorf("yükleme dizini oluşturulamadı (%s): %w", d, err)
		}
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("yükleme dizini çözümlenemedi: %w", err)
	}

	return &FileStorage{
		baseDir:    baseDir,
		absBaseDir: absBase,
		signSecret: signSecret,
		videoProc:  videoProc,
	}, nil
}

// Driver aktif depolama sürücüsü adını döner
func (s *FileStorage) Driver() string {
	return "local"
}

// ValidateImageMagicBytes dosyanın ikili imzasını (magic bytes) kontrol eder ve gerçek MIME tipini döner
func ValidateImageMagicBytes(data []byte) (string, error) {
	if len(data) < 12 {
		return "", errors.New("geçersiz veya çok küçük görsel dosyası")
	}

	// JPEG: FF D8 FF
	if data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg", nil
	}

	// PNG: 89 50 4E 47 0D 0A 1A 0A
	pngSig := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if bytes.HasPrefix(data, pngSig) {
		return "image/png", nil
	}

	// WebP: RIFF....WEBP + VP8 / VP8L / VP8X
	if len(data) >= 16 &&
		bytes.Equal(data[0:4], []byte("RIFF")) &&
		bytes.Equal(data[8:12], []byte("WEBP")) &&
		(bytes.Equal(data[12:16], []byte("VP8 ")) || bytes.Equal(data[12:16], []byte("VP8L")) || bytes.Equal(data[12:16], []byte("VP8X"))) {
		return "image/webp", nil
	}

	detected := http.DetectContentType(data)
	return "", fmt.Errorf("geçersiz görsel formatı (algılanan: %s). Yalnızca gerçek JPG, PNG veya WebP görselleri kabul edilir", detected)
}

// ValidateVideoMagicBytes video başlığındaki ikili imzayı (magic bytes) kontrol eder ve güvenli uzantıyı döner
func ValidateVideoMagicBytes(header []byte) (string, error) {
	if len(header) < 12 {
		return "", errors.New("geçersiz veya çok küçük video dosyası")
	}

	// WebM / Matroska: EBML başlığı (1A 45 DF A3)
	if header[0] == 0x1A && header[1] == 0x45 && header[2] == 0xDF && header[3] == 0xA3 {
		return ".webm", nil
	}

	// ISO Base Media File Format (MP4 / QuickTime MOV): [4:8] == "ftyp"
	if bytes.Equal(header[4:8], []byte("ftyp")) {
		brand := string(header[8:12])
		switch brand {
		case "qt  ":
			return ".mov", nil
		case "isom", "iso2", "iso3", "iso4", "iso5", "iso6", "mp41", "mp42", "M4V ", "avc1", "MSNV", "mp71", "dash", "3gp4", "3gp5", "3gp6":
			return ".mp4", nil
		}
	}

	return "", errors.New("geçersiz video imzası. Yalnızca gerçek MP4, WebM veya MOV video dosyaları kabul edilir")
}

// sanitizeAndReencodeImage görseli magic bytes ile doğrular, piksel bombası kontrolünden geçirir
// ve JPEG/PNG için sunucuda yeniden kodlayarak EXIF/GPS/polyglot verilerini temizler
func sanitizeAndReencodeImage(raw []byte) ([]byte, string, string, error) {
	mimeType, err := ValidateImageMagicBytes(raw)
	if err != nil {
		return nil, "", "", err
	}

	switch mimeType {
	case "image/jpeg":
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			return nil, "", "", errors.New("bozuk veya geçersiz JPEG dosyası")
		}
		if err := checkImageDimensions(cfg); err != nil {
			return nil, "", "", err
		}
		img, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, "", "", errors.New("JPEG görseli çözümlenemedi")
		}
		var out bytes.Buffer
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 90}); err != nil {
			return nil, "", "", fmt.Errorf("JPEG yeniden kodlanamadı: %w", err)
		}
		return out.Bytes(), ".jpg", "image/jpeg", nil

	case "image/png":
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			return nil, "", "", errors.New("bozuk veya geçersiz PNG dosyası")
		}
		if err := checkImageDimensions(cfg); err != nil {
			return nil, "", "", err
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, "", "", errors.New("PNG görseli çözümlenemedi")
		}
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			return nil, "", "", fmt.Errorf("PNG yeniden kodlanamadı: %w", err)
		}
		return out.Bytes(), ".png", "image/png", nil

	case "image/webp":
		return raw, ".webp", "image/webp", nil

	default:
		return nil, "", "", errors.New("desteklenmeyen görsel formatı")
	}
}

func checkImageDimensions(cfg image.Config) error {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return errors.New("geçersiz görsel boyutları")
	}
	if cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension || cfg.Width*cfg.Height > MaxImagePixels {
		return errors.New("görsel çözünürlüğü izin verilen maksimum sınırı aşıyor")
	}
	return nil
}

func readAndSanitizeImage(file io.Reader, maxBytes int64) ([]byte, string, string, error) {
	raw, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, "", "", fmt.Errorf("görsel verisi okunamadı: %w", err)
	}
	if int64(len(raw)) > maxBytes {
		return nil, "", "", fmt.Errorf("görsel boyutu izin verilen sınırı (%d MB) aşıyor", maxBytes>>20)
	}
	return sanitizeAndReencodeImage(raw)
}

func readAndProcessVideo(ctx context.Context, file io.Reader, vp *VideoProcessor) ([]byte, string, string, int, error) {
	raw, err := io.ReadAll(io.LimitReader(file, MaxVideoBytes+1))
	if err != nil {
		return nil, "", "", 0, fmt.Errorf("video verisi okunamadı: %w", err)
	}
	if int64(len(raw)) > MaxVideoBytes {
		return nil, "", "", 0, fmt.Errorf("video boyutu en fazla %d MB olabilir", MaxVideoBytes>>20)
	}

	ext, err := ValidateVideoMagicBytes(raw)
	if err != nil {
		return nil, "", "", 0, err
	}

	cleanBytes, finalExt, probedMs, err := vp.ProcessVideo(ctx, raw, ext)
	if err != nil {
		return nil, "", "", 0, err
	}

	contentType := "video/webm"
	if finalExt == ".mp4" {
		contentType = "video/mp4"
	} else if finalExt == ".mov" {
		contentType = "video/quicktime"
	}

	return cleanBytes, finalExt, contentType, probedMs, nil
}

// SaveImage yüklenen fotoğrafı magic bytes + yeniden kodlama (EXIF temizliği) ile diske kaydeder
func (s *FileStorage) SaveImage(_ context.Context, file multipart.File, _ *multipart.FileHeader) (string, error) {
	cleanBytes, ext, _, err := readAndSanitizeImage(file, MaxImageBytes)
	if err != nil {
		return "", err
	}
	return s.writeBytesToSubDir(cleanBytes, "", ext)
}

// SaveThumbnail videonun kapak görselini magic bytes + yeniden kodlama ile thumbnails/ klasörüne kaydeder
func (s *FileStorage) SaveThumbnail(_ context.Context, file multipart.File, _ *multipart.FileHeader) (string, error) {
	cleanBytes, ext, _, err := readAndSanitizeImage(file, MaxThumbnailBytes)
	if err != nil {
		return "", err
	}
	return s.writeBytesToSubDir(cleanBytes, "thumbnails", ext)
}

// SaveVideo yüklenen videoyu magic bytes (+ kuruluysa FFmpeg) ile işleyip videos/ klasörüne kaydeder
func (s *FileStorage) SaveVideo(ctx context.Context, file multipart.File, _ *multipart.FileHeader) (string, int, error) {
	cleanBytes, ext, _, probedMs, err := readAndProcessVideo(ctx, file, s.videoProc)
	if err != nil {
		return "", 0, err
	}
	mediaURL, err := s.writeBytesToSubDir(cleanBytes, "videos", ext)
	if err != nil {
		return "", 0, err
	}
	return mediaURL, probedMs, nil
}

func (s *FileStorage) writeBytesToSubDir(data []byte, subDir, ext string) (string, error) {
	fileName := generateRandomFileName(ext)

	targetDir := s.baseDir
	if subDir != "" {
		targetDir = filepath.Join(s.baseDir, subDir)
	}
	targetPath := filepath.Join(targetDir, fileName)

	if err := os.WriteFile(targetPath, data, 0640); err != nil {
		return "", fmt.Errorf("dosya yazılamadı: %w", err)
	}

	if subDir != "" {
		return fmt.Sprintf("/uploads/%s/%s", subDir, fileName), nil
	}
	return fmt.Sprintf("/uploads/%s", fileName), nil
}

func generateRandomFileName(ext string) string {
	randBytes := make([]byte, 16)
	_, _ = rand.Read(randBytes)
	return fmt.Sprintf("%d_%s%s", time.Now().UnixNano(), hex.EncodeToString(randBytes), ext)
}

// ResolveSafePath göreceli medya URL'sini baseDir sınırları içinde güvenli mutlak disk yoluna çözer
func (s *FileStorage) ResolveSafePath(mediaURL string) (string, error) {
	cleanURL := strings.TrimSpace(mediaURL)
	if idx := strings.IndexByte(cleanURL, '?'); idx >= 0 {
		cleanURL = cleanURL[:idx]
	}
	trimmed := strings.TrimPrefix(cleanURL, "/")
	trimmed = strings.TrimPrefix(trimmed, "uploads/")
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return "", errors.New("geçersiz dosya yolu")
	}

	cleaned := filepath.Clean(filepath.FromSlash(trimmed))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) || filepath.IsAbs(cleaned) || filepath.VolumeName(cleaned) != "" {
		return "", errors.New("geçersiz dosya yolu")
	}

	candidate := filepath.Join(s.absBaseDir, cleaned)
	absCandidate, err := filepath.Abs(candidate)
	if err != nil {
		return "", errors.New("dosya yolu çözümlenemedi")
	}

	prefix := s.absBaseDir + string(filepath.Separator)
	if !strings.HasPrefix(absCandidate, prefix) {
		return "", errors.New("yetkisiz dizin erişimi engellendi")
	}

	return absCandidate, nil
}

// ReadBytes yerel diskten medya içeriğini güvenli biçimde okur
func (s *FileStorage) ReadBytes(_ context.Context, mediaRef string) ([]byte, error) {
	safePath, err := s.ResolveSafePath(mediaRef)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(safePath)
}

// OpenStream yerel diskten medya akışı açar (ZIP dışa aktarma için)
func (s *FileStorage) OpenStream(_ context.Context, mediaRef string) (io.ReadCloser, string, error) {
	safePath, err := s.ResolveSafePath(mediaRef)
	if err != nil {
		return nil, "", err
	}
	f, err := os.Open(safePath)
	if err != nil {
		return nil, "", err
	}
	return f, filepath.Ext(safePath), nil
}

// DeleteMedia görseli veya videoyu yerel diskten siler
func (s *FileStorage) DeleteMedia(_ context.Context, mediaRef string) error {
	if strings.TrimSpace(mediaRef) == "" {
		return nil
	}
	localPath, err := s.ResolveSafePath(mediaRef)
	if err != nil {
		return nil
	}
	if err := os.Remove(localPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("dosya silinemedi: %w", err)
	}
	return nil
}

// SignReadURL yerel medya için kısa ömürlü HMAC imzalı URL üretir
func (s *FileStorage) SignReadURL(mediaRef string, ttl time.Duration) string {
	return security.SignMediaURL(mediaRef, s.signSecret, ttl)
}

// PresignUploadURL yerel sürücüde desteklenmez (yalnızca R2/S3 doğrudan yükleme içindir)
func (s *FileStorage) PresignUploadURL(_ context.Context, _, _ string, _ time.Duration) (string, string, error) {
	return "", "", errors.New("doğrudan imzalı yükleme bağlantısı (Presigned PUT URL) yalnızca STORAGE_DRIVER=r2 etkinleştirildiğinde kullanılabilir")
}
