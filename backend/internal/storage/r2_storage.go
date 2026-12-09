package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	r2RefPrefix      = "r2://"
	r2Region         = "auto"
	r2Service        = "s3"
	emptySHA256Hex   = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	unsignedPayload  = "UNSIGNED-PAYLOAD"
)

// R2Config Cloudflare R2 özel (private) kova bağlantı parametreleridir
type R2Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	BucketName      string
	Endpoint        string // Opsiyonel: test veya özel S3 uyumlu uç nokta için
}

// R2Storage Cloudflare R2 Private Bucket üzerinde AWS SigV4 ile güvenli medya depolama sağlar
type R2Storage struct {
	accountID       string
	accessKeyID     string
	secretAccessKey string
	bucketName      string
	scheme          string
	host            string
	httpClient      *http.Client
	videoProc       *VideoProcessor
	localFallback   *FileStorage
}

// NewR2Storage yeni bir Cloudflare R2 özel depolama istemcisi oluşturur
func NewR2Storage(cfg R2Config, videoProc *VideoProcessor, localFallback *FileStorage) (*R2Storage, error) {
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" || strings.TrimSpace(cfg.BucketName) == "" {
		return nil, errors.New("R2 erişim anahtarları ve kova adı zorunludur")
	}

	scheme := "https"
	host := ""
	if strings.TrimSpace(cfg.Endpoint) != "" {
		parsed, err := url.Parse(strings.TrimSpace(cfg.Endpoint))
		if err != nil || parsed.Host == "" {
			return nil, fmt.Errorf("geçersiz R2 uç noktası: %s", cfg.Endpoint)
		}
		scheme = parsed.Scheme
		host = parsed.Host
	} else {
		if strings.TrimSpace(cfg.AccountID) == "" {
			return nil, errors.New("R2_ACCOUNT_ID zorunludur")
		}
		host = fmt.Sprintf("%s.r2.cloudflarestorage.com", strings.TrimSpace(cfg.AccountID))
	}

	return &R2Storage{
		accountID:       strings.TrimSpace(cfg.AccountID),
		accessKeyID:     strings.TrimSpace(cfg.AccessKeyID),
		secretAccessKey: strings.TrimSpace(cfg.SecretAccessKey),
		bucketName:      strings.TrimSpace(cfg.BucketName),
		scheme:          scheme,
		host:            host,
		httpClient:      &http.Client{Timeout: 60 * time.Second},
		videoProc:       videoProc,
		localFallback:   localFallback,
	}, nil
}

// Driver aktif depolama sürücüsü adını döner
func (r *R2Storage) Driver() string {
	return "r2"
}

// SaveImage görseli magic bytes + sunucu tarafı yeniden kodlama (EXIF temizliği) sonrası özel R2 kovasına yükler
func (r *R2Storage) SaveImage(ctx context.Context, file multipart.File, _ *multipart.FileHeader) (string, error) {
	cleanBytes, ext, contentType, err := readAndSanitizeImage(file, MaxImageBytes)
	if err != nil {
		return "", err
	}
	objectKey := "images/" + generateRandomFileName(ext)
	if err := r.putObject(ctx, objectKey, cleanBytes, contentType); err != nil {
		return "", err
	}
	return r2RefPrefix + objectKey, nil
}

// SaveThumbnail kapak görselini yeniden kodlayıp özel R2 kovasına yükler
func (r *R2Storage) SaveThumbnail(ctx context.Context, file multipart.File, _ *multipart.FileHeader) (string, error) {
	cleanBytes, ext, contentType, err := readAndSanitizeImage(file, MaxThumbnailBytes)
	if err != nil {
		return "", err
	}
	objectKey := "thumbnails/" + generateRandomFileName(ext)
	if err := r.putObject(ctx, objectKey, cleanBytes, contentType); err != nil {
		return "", err
	}
	return r2RefPrefix + objectKey, nil
}

// SaveVideo videoyu magic bytes (+ kuruluysa FFmpeg) ile işleyip özel R2 kovasına yükler
func (r *R2Storage) SaveVideo(ctx context.Context, file multipart.File, _ *multipart.FileHeader) (string, int, error) {
	cleanBytes, ext, contentType, probedMs, err := readAndProcessVideo(ctx, file, r.videoProc)
	if err != nil {
		return "", 0, err
	}
	objectKey := "videos/" + generateRandomFileName(ext)
	if err := r.putObject(ctx, objectKey, cleanBytes, contentType); err != nil {
		return "", 0, err
	}
	return r2RefPrefix + objectKey, probedMs, nil
}

// ReadBytes R2 özel kovasından (veya eski yerel kayıtlardan) nesne baytlarını okur
func (r *R2Storage) ReadBytes(ctx context.Context, mediaRef string) ([]byte, error) {
	key, isR2 := extractR2Key(mediaRef)
	if !isR2 {
		if r.localFallback != nil {
			return r.localFallback.ReadBytes(ctx, mediaRef)
		}
		return nil, errors.New("geçersiz R2 medya referansı")
	}

	rc, _, err := r.getObject(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	return io.ReadAll(io.LimitReader(rc, MaxVideoBytes+1))
}

// OpenStream R2 özel kovasından akış açar (ZIP dışa aktarma için)
func (r *R2Storage) OpenStream(ctx context.Context, mediaRef string) (io.ReadCloser, string, error) {
	key, isR2 := extractR2Key(mediaRef)
	if !isR2 {
		if r.localFallback != nil {
			return r.localFallback.OpenStream(ctx, mediaRef)
		}
		return nil, "", errors.New("geçersiz R2 medya referansı")
	}

	rc, ext, err := r.getObject(ctx, key)
	if err != nil {
		return nil, "", err
	}
	return rc, ext, nil
}

// DeleteMedia nesneyi R2 özel kovasından siler
func (r *R2Storage) DeleteMedia(ctx context.Context, mediaRef string) error {
	if strings.TrimSpace(mediaRef) == "" {
		return nil
	}
	key, isR2 := extractR2Key(mediaRef)
	if !isR2 {
		if r.localFallback != nil {
			return r.localFallback.DeleteMedia(ctx, mediaRef)
		}
		return nil
	}
	return r.deleteObject(ctx, key)
}

// SignReadURL özel R2 kovasındaki bir nesne için kısa ömürlü Presigned GET URL üretir (kova herkese kapalı kalır)
func (r *R2Storage) SignReadURL(mediaRef string, ttl time.Duration) string {
	key, isR2 := extractR2Key(mediaRef)
	if !isR2 {
		if r.localFallback != nil {
			return r.localFallback.SignReadURL(mediaRef, ttl)
		}
		return mediaRef
	}
	return r.presignURL(http.MethodGet, key, ttl, time.Now().UTC())
}

// PresignUploadURL istemcinin doğrudan özel R2 kovasına yüklemesi için 5 dakikalık Presigned PUT URL üretir
func (r *R2Storage) PresignUploadURL(_ context.Context, mediaType, contentType string, ttl time.Duration) (string, string, error) {
	if ttl <= 0 || ttl > 15*time.Minute {
		ttl = 5 * time.Minute
	}

	var folder, ext string
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "video":
		folder = "videos"
		switch strings.ToLower(strings.TrimSpace(contentType)) {
		case "video/mp4":
			ext = ".mp4"
		case "video/quicktime":
			ext = ".mov"
		case "video/webm", "":
			ext = ".webm"
		default:
			return "", "", errors.New("yalnızca video/mp4, video/webm veya video/quicktime desteklenir")
		}
	case "thumbnail":
		folder = "thumbnails"
		ext = ".jpg"
	case "image", "":
		folder = "images"
		switch strings.ToLower(strings.TrimSpace(contentType)) {
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		case "image/jpeg", "image/jpg", "":
			ext = ".jpg"
		default:
			return "", "", errors.New("yalnızca image/jpeg, image/png veya image/webp desteklenir")
		}
	default:
		return "", "", errors.New("geçersiz media_type (image, video veya thumbnail olmalıdır)")
	}

	objectKey := folder + "/" + generateRandomFileName(ext)
	uploadURL := r.presignURL(http.MethodPut, objectKey, ttl, time.Now().UTC())
	return uploadURL, r2RefPrefix + objectKey, nil
}

func extractR2Key(mediaRef string) (string, bool) {
	trimmed := strings.TrimSpace(mediaRef)
	if !strings.HasPrefix(trimmed, r2RefPrefix) {
		return "", false
	}
	key := strings.TrimPrefix(trimmed, r2RefPrefix)
	if idx := strings.IndexByte(key, '?'); idx >= 0 {
		key = key[:idx]
	}
	key = strings.TrimLeft(path.Clean("/"+key), "/")
	if key == "" || key == "." || strings.Contains(key, "..") {
		return "", false
	}
	return key, true
}

func (r *R2Storage) canonicalURI(objectKey string) string {
	segments := strings.Split(strings.TrimLeft(objectKey, "/"), "/")
	encoded := make([]string, 0, len(segments)+1)
	encoded = append(encoded, awsURIEncode(r.bucketName))
	for _, seg := range segments {
		if seg != "" {
			encoded = append(encoded, awsURIEncode(seg))
		}
	}
	return "/" + strings.Join(encoded, "/")
}

func (r *R2Storage) putObject(ctx context.Context, objectKey string, data []byte, contentType string) error {
	now := time.Now().UTC()
	uri := r.canonicalURI(objectKey)
	endpointURL := fmt.Sprintf("%s://%s%s", r.scheme, r.host, uri)

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpointURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(data))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	payloadHash := sha256Hex(data)
	r.signRequest(req, uri, payloadHash, contentType, now)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("R2 yükleme bağlantı hatası: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("R2 yükleme hatası (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(bodySnippet)))
	}
	return nil
}

func (r *R2Storage) getObject(ctx context.Context, objectKey string) (io.ReadCloser, string, error) {
	now := time.Now().UTC()
	uri := r.canonicalURI(objectKey)
	endpointURL := fmt.Sprintf("%s://%s%s", r.scheme, r.host, uri)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpointURL, nil)
	if err != nil {
		return nil, "", err
	}
	r.signRequest(req, uri, emptySHA256Hex, "", now)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("R2 okuma bağlantı hatası: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, "", fmt.Errorf("R2 okuma hatası (HTTP %d)", resp.StatusCode)
	}
	return resp.Body, filepath.Ext(objectKey), nil
}

func (r *R2Storage) deleteObject(ctx context.Context, objectKey string) error {
	now := time.Now().UTC()
	uri := r.canonicalURI(objectKey)
	endpointURL := fmt.Sprintf("%s://%s%s", r.scheme, r.host, uri)

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpointURL, nil)
	if err != nil {
		return err
	}
	r.signRequest(req, uri, emptySHA256Hex, "", now)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("R2 silme bağlantı hatası: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("R2 silme hatası (HTTP %d)", resp.StatusCode)
	}
	return nil
}

func (r *R2Storage) signRequest(req *http.Request, canonicalURI, payloadHash, contentType string, now time.Time) {
	amzDate := now.Format("20060102T150405Z")
	dateStamp := amzDate[:8]

	req.Header.Set("Host", r.host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	var canonicalHeaders strings.Builder
	var signedHeaders string
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
		canonicalHeaders.WriteString("content-type:" + contentType + "\n")
		canonicalHeaders.WriteString("host:" + r.host + "\n")
		canonicalHeaders.WriteString("x-amz-content-sha256:" + payloadHash + "\n")
		canonicalHeaders.WriteString("x-amz-date:" + amzDate + "\n")
		signedHeaders = "content-type;host;x-amz-content-sha256;x-amz-date"
	} else {
		canonicalHeaders.WriteString("host:" + r.host + "\n")
		canonicalHeaders.WriteString("x-amz-content-sha256:" + payloadHash + "\n")
		canonicalHeaders.WriteString("x-amz-date:" + amzDate + "\n")
		signedHeaders = "host;x-amz-content-sha256;x-amz-date"
	}

	canonicalReq := strings.Join([]string{
		req.Method,
		canonicalURI,
		"",
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, r2Region, r2Service)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalReq)),
	}, "\n")

	sigKey := deriveSigningKey(r.secretAccessKey, dateStamp, r2Region, r2Service)
	signature := hex.EncodeToString(hmacSHA256(sigKey, stringToSign))

	authHeader := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		r.accessKeyID, scope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", authHeader)
}

func (r *R2Storage) presignURL(method, objectKey string, ttl time.Duration, now time.Time) string {
	secs := int64(ttl.Seconds())
	if secs < 60 {
		secs = 60
	}
	if secs > 3600 {
		secs = 3600
	}

	amzDate := now.Format("20060102T150405Z")
	dateStamp := amzDate[:8]
	scope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, r2Region, r2Service)
	credential := fmt.Sprintf("%s/%s", r.accessKeyID, scope)
	uri := r.canonicalURI(objectKey)

	// Query parametreleri AWS SigV4 gereği alfabetik sıralıdır
	canonicalQuery := strings.Join([]string{
		"X-Amz-Algorithm=AWS4-HMAC-SHA256",
		"X-Amz-Credential=" + awsURIEncode(credential),
		"X-Amz-Date=" + amzDate,
		"X-Amz-Expires=" + strconv.FormatInt(secs, 10),
		"X-Amz-SignedHeaders=host",
	}, "&")

	canonicalHeaders := "host:" + r.host + "\n"
	canonicalReq := strings.Join([]string{
		method,
		uri,
		canonicalQuery,
		canonicalHeaders,
		"host",
		unsignedPayload,
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalReq)),
	}, "\n")

	sigKey := deriveSigningKey(r.secretAccessKey, dateStamp, r2Region, r2Service)
	signature := hex.EncodeToString(hmacSHA256(sigKey, stringToSign))

	return fmt.Sprintf("%s://%s%s?%s&X-Amz-Signature=%s", r.scheme, r.host, uri, canonicalQuery, signature)
}

func deriveSigningKey(secretKey, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// awsURIEncode RFC 3986 uyumlu S3/R2 URL kodlaması yapar (boşluk %20, ~ dokunulmaz)
func awsURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
