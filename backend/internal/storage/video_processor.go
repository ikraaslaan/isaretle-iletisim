package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const MaxServerVideoDurationSec = 15.5

// VideoProcessor sunucuda FFmpeg/FFprobe varsa videoları yeniden kodlar, metadata/sesi temizler ve gerçek süreyi doğrular
type VideoProcessor struct {
	ffmpegBin  string
	ffprobeBin string
}

// NewVideoProcessor sistemde veya verilen yolda FFmpeg/FFprobe ikililerini arar
func NewVideoProcessor(ffmpegPath, ffprobePath string) *VideoProcessor {
	ff := resolveBinary(ffmpegPath, "ffmpeg")
	fp := resolveBinary(ffprobePath, "ffprobe")
	return &VideoProcessor{
		ffmpegBin:  ff,
		ffprobeBin: fp,
	}
}

func resolveBinary(explicitPath, name string) string {
	trimmed := strings.TrimSpace(explicitPath)
	if trimmed != "" {
		if path, err := exec.LookPath(trimmed); err == nil {
			return path
		}
		return ""
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	return ""
}

// Available sunucuda FFmpeg video işleme desteğinin aktif olup olmadığını döner
func (vp *VideoProcessor) Available() bool {
	return vp != nil && vp.ffmpegBin != ""
}

// ProbeAvailable sunucuda FFprobe süre doğrulama desteğinin aktif olup olmadığını döner
func (vp *VideoProcessor) ProbeAvailable() bool {
	return vp != nil && vp.ffprobeBin != ""
}

// ProcessVideo FFmpeg kuruluysa videoyu yeniden kodlar, tüm EXIF/container metadata ve sesi (-an) temizler,
// FFprobe kuruluysa gerçek süreyi ölçüp sınırı aşan videoları reddeder. Kurulu değilse ham veriyi güvenle geri döner.
func (vp *VideoProcessor) ProcessVideo(ctx context.Context, rawBytes []byte, detectedExt string) ([]byte, string, int, error) {
	if vp == nil || (vp.ffmpegBin == "" && vp.ffprobeBin == "") {
		return rawBytes, detectedExt, 0, nil
	}

	tmpDir, err := os.MkdirTemp("", "tid-video-*")
	if err != nil {
		return nil, "", 0, fmt.Errorf("geçici video işleme dizini oluşturulamadı: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "input"+detectedExt)
	if err := os.WriteFile(inPath, rawBytes, 0600); err != nil {
		return nil, "", 0, fmt.Errorf("geçici video yazılamadı: %w", err)
	}

	var durationMs int
	if vp.ffprobeBin != "" {
		durSec, probeErr := vp.probeDurationSec(ctx, inPath)
		if probeErr == nil && durSec > 0 {
			if durSec > MaxServerVideoDurationSec {
				return nil, "", 0, fmt.Errorf("video süresi izin verilen 15 saniye sınırını aşıyor (ölçülen: %.1f sn)", durSec)
			}
			durationMs = int(math.Round(durSec * 1000))
		}
	}

	if vp.ffmpegBin == "" {
		return rawBytes, detectedExt, durationMs, nil
	}

	outPath := filepath.Join(tmpDir, "clean.mp4")
	ffCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		ffCtx,
		vp.ffmpegBin,
		"-y",
		"-i", inPath,
		"-map_metadata", "-1", // Tüm container/cihaz/GPS üst verilerini temizle
		"-an",                 // Ses akışını tamamen kaldır (mahremiyet + boyut)
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "24",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		"-t", "15",
		outPath,
	)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, "", 0, fmt.Errorf("video sunucuda yeniden kodlanamadı: %w", err)
	}

	cleanBytes, err := os.ReadFile(outPath)
	if err != nil || len(cleanBytes) == 0 {
		return nil, "", 0, errors.New("yeniden kodlanan video dosyası okunamadı")
	}
	if int64(len(cleanBytes)) > MaxVideoBytes {
		return nil, "", 0, fmt.Errorf("işlenen video boyutu en fazla %d MB olabilir", MaxVideoBytes>>20)
	}

	return cleanBytes, ".mp4", durationMs, nil
}

func (vp *VideoProcessor) probeDurationSec(ctx context.Context, filePath string) (float64, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		probeCtx,
		vp.ffprobeBin,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		filePath,
	)
	out, err := cmd.Output()
	if err != nil {
		return 0, err
	}
	val, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, errors.New("video süresi çözümlenemedi")
	}
	return val, nil
}
