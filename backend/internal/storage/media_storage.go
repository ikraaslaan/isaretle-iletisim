package storage

import (
	"context"
	"io"
	"mime/multipart"
	"time"
)

// MediaStorage yerel disk (FileStorage) ve Cloudflare R2 (R2Storage) için ortak güvenli medya depolama arayüzüdür
type MediaStorage interface {
	Driver() string
	SaveImage(ctx context.Context, file multipart.File, header *multipart.FileHeader) (string, error)
	SaveThumbnail(ctx context.Context, file multipart.File, header *multipart.FileHeader) (string, error)
	SaveVideo(ctx context.Context, file multipart.File, header *multipart.FileHeader) (mediaRef string, probedDurationMs int, err error)
	ReadBytes(ctx context.Context, mediaRef string) ([]byte, error)
	OpenStream(ctx context.Context, mediaRef string) (reader io.ReadCloser, ext string, err error)
	DeleteMedia(ctx context.Context, mediaRef string) error
	SignReadURL(mediaRef string, ttl time.Duration) string
	PresignUploadURL(ctx context.Context, mediaType, contentType string, ttl time.Duration) (uploadURL string, mediaRef string, err error)
}
