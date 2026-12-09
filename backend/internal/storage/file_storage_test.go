package storage

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"testing"
)

type bytesMultipartFile struct {
	*bytes.Reader
}

func (b bytesMultipartFile) Close() error { return nil }

func TestSaveImageStripsPolyglotAndRejectsFakeExtension(t *testing.T) {
	tmpDir := t.TempDir()
	st, err := NewFileStorage(tmpDir)
	if err != nil {
		t.Fatalf("storage oluşturulamadı: %v", err)
	}

	// 1. Sahte .jpg (metin/script içeriği) reddedilmeli
	fake := bytesMultipartFile{bytes.NewReader([]byte("<script>alert(1)</script>"))}
	if _, err := st.SaveImage(context.Background(), fake, nil); err == nil {
		t.Fatal("sahte görsel magic bytes kontrolünden geçmemeliydi")
	}

	// 2. Geçerli JPEG + sonuna eklenmiş polyglot payload -> yeniden kodlama ile temizlenmeli
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("test JPEG üretilemedi: %v", err)
	}
	payload := []byte("<?php system($_GET['cmd']); ?>")
	buf.Write(payload)

	savedURL, err := st.SaveImage(context.Background(), bytesMultipartFile{bytes.NewReader(buf.Bytes())}, nil)
	if err != nil {
		t.Fatalf("geçerli JPEG kaydedilemedi: %v", err)
	}

	savedPath, err := st.ResolveSafePath(savedURL)
	if err != nil {
		t.Fatalf("kayıtlı yol çözümlenemedi: %v", err)
	}
	diskBytes, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatalf("kayıtlı dosya okunamadı: %v", err)
	}
	if bytes.Contains(diskBytes, payload) {
		t.Fatal("yeniden kodlama polyglot payload'ı temizlemedi")
	}
	if _, err := ValidateImageMagicBytes(diskBytes); err != nil {
		t.Fatalf("yeniden kodlanan dosya geçerli görsel değil: %v", err)
	}
}

func TestValidateVideoMagicBytesAndPathTraversal(t *testing.T) {
	tmpDir := t.TempDir()
	st, err := NewFileStorage(tmpDir)
	if err != nil {
		t.Fatalf("storage oluşturulamadı: %v", err)
	}

	// Geçerli WebM EBML başlığı
	if ext, err := ValidateVideoMagicBytes([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x86, 0x81, 0x01, 0x00, 0x00, 0x00}); err != nil || ext != ".webm" {
		t.Fatalf("geçerli WebM reddedildi: ext=%s err=%v", ext, err)
	}

	// Geçerli MP4 ftyp başlığı
	mp4Hdr := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0x00, 0x00, 0x02, 0x00}
	if ext, err := ValidateVideoMagicBytes(mp4Hdr); err != nil || ext != ".mp4" {
		t.Fatalf("geçerli MP4 reddedildi: ext=%s err=%v", ext, err)
	}

	// Sahte video reddedilmeli
	if _, err := ValidateVideoMagicBytes([]byte("not a real video file at all")); err == nil {
		t.Fatal("sahte video dosyası reddedilmeliydi")
	}

	// Path traversal girişimleri engellenmeli
	for _, bad := range []string{"/uploads/../../.env", "../secret.txt", "/uploads/videos/../../../windows/win.ini", ""} {
		if _, err := st.ResolveSafePath(bad); err == nil {
			t.Fatalf("path traversal engellenmedi: %s", bad)
		}
	}
}
