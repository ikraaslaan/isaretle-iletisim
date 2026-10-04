package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"os"
	"strings"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/repository"
	"isaretle-iletisim/backend/internal/storage"
)

// AIQueueJob arka planda asenkron işlenecek yapay zeka analiz işidir
type AIQueueJob struct {
	SubmissionID string
	SignLabel    string
	LocalPath    string
}

// SubmissionService fotoğraf yükleme iş kurallarını ve arka plan yapay zeka kuyruğunu yönetir
type SubmissionService struct {
	repo      *repository.SubmissionRepository
	storage   *storage.FileStorage
	aiService *AIService
	aiQueue   chan AIQueueJob
}

// NewSubmissionService yeni bir SubmissionService örneği oluşturur ve arka plan işçisini başlatır
func NewSubmissionService(repo *repository.SubmissionRepository, storage *storage.FileStorage, aiService *AIService) *SubmissionService {
	s := &SubmissionService{
		repo:      repo,
		storage:   storage,
		aiService: aiService,
		aiQueue:   make(chan AIQueueJob, 100),
	}

	// Arka plan AI kuyruk işçisi (goroutine)
	go s.startAIWorker()

	return s
}

// startAIWorker arka planda kuyruktaki fotoğrafları Ollama (gemma4:12b) ile sırayla inceler
func (s *SubmissionService) startAIWorker() {
	for job := range s.aiQueue {
		log.Printf("🤖 [AI Kuyruğu] Gönderi analiz ediliyor: ID=%s, İşaret=%s\n", job.SubmissionID, job.SignLabel)

		imgBytes, err := os.ReadFile(job.LocalPath)
		if err != nil {
			log.Printf("❌ [AI Kuyruğu] Görsel okunamadı (%s): %v\n", job.LocalPath, err)
			continue
		}

		if s.aiService == nil {
			log.Println("⚠️ [AI Kuyruğu] AIService yapılandırılmamış")
			continue
		}

		// Yerel Ollama modelini çağır
		result, err := s.aiService.ValidateSignPhoto(context.Background(), job.SignLabel, imgBytes)
		if err != nil {
			log.Printf("❌ [AI Kuyruğu] Yapay zeka analizi hata verdi (%s): %v\n", job.SubmissionID, err)
			result = &models.AIValidationResult{
				Passed:     false,
				Confidence: 50,
				Reasoning:  fmt.Sprintf("Yapay zeka analizinde hata oluştu: %v", err),
			}
		}

		// Veritabanında ai_validation_result alanını güncelle
		if err := s.repo.UpdateAIValidationResult(context.Background(), job.SubmissionID, result); err != nil {
			log.Printf("❌ [AI Kuyruğu] DB güncelleme hatası (%s): %v\n", job.SubmissionID, err)
		} else {
			log.Printf("✅ [AI Kuyruğu] Analiz tamamlandı: ID=%s, Kalite Skoru=%d, Onaylandı=%v\n", job.SubmissionID, result.Confidence, result.Passed)
		}
	}
}

const MaxPendingSubmissions = 12

// UploadPhoto kullanıcının çektiği veya yüklediği fotoğrafı kaydeder ve veritabanı kaydı açar
func (s *SubmissionService) UploadPhoto(ctx context.Context, userID, signLabel string, file multipart.File, header *multipart.FileHeader, aiResult *models.AIValidationResult) (*models.Submission, error) {
	label := strings.ToUpper(strings.TrimSpace(signLabel))
	if label == "" {
		return nil, errors.New("lütfen yaptığınız işaretin etiketini (kelimesini) giriniz")
	}

	if file == nil || header == nil {
		return nil, errors.New("lütfen yüklenecek bir fotoğraf seçiniz")
	}

	// 12 adet incelenmeyen fotoğraf kuralı kontrolü
	stats, err := s.repo.GetUserStats(ctx, userID)
	if err != nil {
		return nil, errors.New("kullanıcı kotası doğrulanamadı")
	}
	if stats != nil && stats.PendingCount >= MaxPendingSubmissions {
		return nil, errors.New("incelenmeyi bekleyen en fazla 12 fotoğrafınız olabilir. Lütfen hakemlerin mevcut yüklemelerinizi değerlendirmesini bekleyiniz")
	}

	// Fotoğrafı diske güvenle kaydet
	imageURL, err := s.storage.SaveImage(file, header)
	if err != nil {
		return nil, err
	}

	// Veritabanı kaydı oluştur (Varsayılan olarak pending durumunda)
	sub := models.Submission{
		UserID:             userID,
		SignLabel:          label,
		ImageURL:           imageURL,
		Status:             models.StatusPending,
		AIValidationResult: aiResult,
	}

	if err := s.repo.CreateSubmission(ctx, &sub); err != nil {
		return nil, err
	}

	// Eğer önceden yapay zeka sonucu iletilmediyse asenkron olarak arka plan kuyruğuna aktar
	if aiResult == nil && s.aiService != nil {
		localPath := s.storage.GetLocalPath(imageURL)
		select {
		case s.aiQueue <- AIQueueJob{
			SubmissionID: sub.ID,
			SignLabel:    sub.SignLabel,
			LocalPath:    localPath,
		}:
			log.Printf("📥 Gönderi AI kuyruğuna alındı: ID=%s (%s)\n", sub.ID, sub.SignLabel)
		default:
			log.Printf("⚠️ AI kuyruğu dolu, iş eklenemedi: ID=%s\n", sub.ID)
		}
	}

	return &sub, nil
}

// GetMySubmissions kullanıcının geçmiş yüklemelerini döner
func (s *SubmissionService) GetMySubmissions(ctx context.Context, userID string) ([]models.Submission, error) {
	return s.repo.GetSubmissionsByUserID(ctx, userID)
}

// GetUserStats kullanıcının yükleme istatistiklerini hesaplar
func (s *SubmissionService) GetUserStats(ctx context.Context, userID string) (*models.UserStatsResponse, error) {
	return s.repo.GetUserStats(ctx, userID)
}

// ConfirmSubmission kullanıcının düşük AI puanına rağmen fotoğrafı hakem incelemesine onaylamasını sağlar
func (s *SubmissionService) ConfirmSubmission(ctx context.Context, id, userID string) (*models.Submission, error) {
	sub, err := s.repo.GetSubmissionByID(ctx, id)
	if err != nil {
		return nil, errors.New("gönderi bulunamadı")
	}
	if sub.UserID != userID {
		return nil, errors.New("bu gönderiyi onaylama yetkiniz yok")
	}

	if sub.AIValidationResult == nil {
		sub.AIValidationResult = &models.AIValidationResult{
			Passed:        true,
			Confidence:    70,
			UserConfirmed: true,
		}
	} else {
		sub.AIValidationResult.UserConfirmed = true
	}

	if err := s.repo.UpdateAIValidationResult(ctx, id, sub.AIValidationResult); err != nil {
		return nil, fmt.Errorf("onay kaydedilemedi: %w", err)
	}

	return sub, nil
}

// DeleteSubmission kullanıcının henüz onaylanmamış bir gönderisini siler ve diski temizler
func (s *SubmissionService) DeleteSubmission(ctx context.Context, id, userID string) error {
	sub, err := s.repo.GetSubmissionByID(ctx, id)
	if err != nil {
		return errors.New("gönderi bulunamadı")
	}
	if sub.UserID != userID {
		return errors.New("bu gönderiyi silme yetkiniz yok")
	}
	if sub.Status == models.StatusApproved {
		return errors.New("onaylanmış fotoğraflar veri setinden silinemez")
	}

	if err := s.repo.DeleteSubmission(ctx, id); err != nil {
		return fmt.Errorf("veritabanından silinemedi: %w", err)
	}

	// Diskteki fiziksel görseli sil
	_ = s.storage.DeleteImage(sub.ImageURL)
	return nil
}
