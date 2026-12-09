package storage

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestR2StorageUploadReadDeleteAndPresign(t *testing.T) {
	var mu sync.Mutex
	objects := make(map[string][]byte)

	r2, err := NewR2Storage(R2Config{
		AccountID:       "acct123",
		AccessKeyID:     "test-access-key",
		SecretAccessKey: "test-secret-key-xyz",
		BucketName:      "tid-private",
	}, nil, nil)
	if err != nil {
		t.Fatalf("R2Storage oluşturulamadı: %v", err)
	}

	r2.httpClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=test-access-key/") {
				return &http.Response{
					StatusCode: http.StatusForbidden,
					Body:       io.NopCloser(strings.NewReader("missing sigv4")),
					Header:     make(http.Header),
				}, nil
			}
			if r.Header.Get("X-Amz-Date") == "" || r.Header.Get("X-Amz-Content-Sha256") == "" {
				return &http.Response{
					StatusCode: http.StatusBadRequest,
					Body:       io.NopCloser(strings.NewReader("missing amz headers")),
					Header:     make(http.Header),
				}, nil
			}

			mu.Lock()
			defer mu.Unlock()
			switch r.Method {
			case http.MethodPut:
				body, _ := io.ReadAll(r.Body)
				objects[r.URL.Path] = body
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(nil)),
					Header:     make(http.Header),
				}, nil
			case http.MethodGet:
				data, ok := objects[r.URL.Path]
				if !ok {
					return &http.Response{
						StatusCode: http.StatusNotFound,
						Body:       io.NopCloser(bytes.NewReader(nil)),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(data)),
					Header:     make(http.Header),
				}, nil
			case http.MethodDelete:
				delete(objects, r.URL.Path)
				return &http.Response{
					StatusCode: http.StatusNoContent,
					Body:       io.NopCloser(bytes.NewReader(nil)),
					Header:     make(http.Header),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusMethodNotAllowed,
					Body:       io.NopCloser(bytes.NewReader(nil)),
					Header:     make(http.Header),
				}, nil
			}
		}),
	}

	// 1. Geçerli JPEG + polyglot payload -> yeniden kodlanarak R2'ye yüklenmeli
	img := image.NewRGBA(image.Rect(0, 0, 12, 12))
	img.Set(1, 1, color.RGBA{R: 10, G: 120, B: 200, A: 255})
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	payload := []byte("POLYGLOT_MARKER")
	buf.Write(payload)

	ref, err := r2.SaveImage(context.Background(), bytesMultipartFile{bytes.NewReader(buf.Bytes())}, nil)
	if err != nil {
		t.Fatalf("R2 SaveImage hatası: %v", err)
	}
	if !strings.HasPrefix(ref, "r2://images/") {
		t.Fatalf("beklenen r2://images/ öneki yok: %s", ref)
	}

	// 2. ReadBytes geri okuyabilmeli ve polyglot temizlenmiş olmalı
	got, err := r2.ReadBytes(context.Background(), ref)
	if err != nil {
		t.Fatalf("R2 ReadBytes hatası: %v", err)
	}
	if bytes.Contains(got, payload) {
		t.Fatal("R2 yüklemesinde polyglot temizlenmedi")
	}

	// 3. Presigned GET URL geçerli SigV4 parametreleri içermeli
	readURL := r2.SignReadURL(ref, 15*time.Minute)
	parsedRead, err := url.Parse(readURL)
	if err != nil {
		t.Fatalf("Presigned GET URL ayrıştırılamadı: %v", err)
	}
	q := parsedRead.Query()
	if q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" || q.Get("X-Amz-Expires") != "900" || q.Get("X-Amz-Signature") == "" {
		t.Fatalf("Presigned GET URL parametreleri eksik: %s", readURL)
	}

	// 4. Presigned PUT URL 5 dakikalık olmalı, zararlı MIME reddedilmeli
	uploadURL, uploadRef, err := r2.PresignUploadURL(context.Background(), "video", "video/mp4", 5*time.Minute)
	if err != nil {
		t.Fatalf("PresignUploadURL hatası: %v", err)
	}
	if !strings.HasPrefix(uploadRef, "r2://videos/") || !strings.Contains(uploadURL, "X-Amz-Expires=300") {
		t.Fatalf("beklenmeyen presigned upload çıktısı: url=%s ref=%s", uploadURL, uploadRef)
	}
	if _, _, err := r2.PresignUploadURL(context.Background(), "image", "application/x-msdownload", 5*time.Minute); err == nil {
		t.Fatal("desteklenmeyen MIME tipi reddedilmeliydi")
	}

	// 5. DeleteMedia nesneyi silmeli
	if err := r2.DeleteMedia(context.Background(), ref); err != nil {
		t.Fatalf("R2 DeleteMedia hatası: %v", err)
	}
	if _, err := r2.ReadBytes(context.Background(), ref); err == nil {
		t.Fatal("silinen nesne okunmamalıydı")
	}
}

func TestVideoProcessorGracefulFallbackWhenFFmpegMissing(t *testing.T) {
	vp := NewVideoProcessor("nonexistent-ffmpeg-binary-xyz", "nonexistent-ffprobe-binary-xyz")
	if vp.Available() {
		t.Fatal("mevcut olmayan ffmpeg için Available() false olmalıydı")
	}
	raw := []byte{0x1A, 0x45, 0xDF, 0xA3, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08}
	out, ext, durMs, err := vp.ProcessVideo(context.Background(), raw, ".webm")
	if err != nil {
		t.Fatalf("FFmpeg yokken hata dönmemeliydi: %v", err)
	}
	if !bytes.Equal(out, raw) || ext != ".webm" || durMs != 0 {
		t.Fatalf("beklenmeyen fallback çıktısı: ext=%s dur=%d", ext, durMs)
	}
}
