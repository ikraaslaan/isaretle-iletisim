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
	ImageURL     string
}

// SubmissionService fotoğraf yükleme iş kurallarını ve arka plan yapay zeka kuyruğunu yönetir
type SubmissionService struct {
	repo        *repository.SubmissionRepository
	batchRepo   *repository.BatchRepository
	storage     *storage.FileStorage
	aiService   *AIService
	dictService *DictionaryService
	aiQueue     chan AIQueueJob
}

// NewSubmissionService yeni bir SubmissionService örneği oluşturur ve arka plan işçisini başlatır
func NewSubmissionService(repo *repository.SubmissionRepository, batchRepo *repository.BatchRepository, storage *storage.FileStorage, aiService *AIService, dictService *DictionaryService) *SubmissionService {
	s := &SubmissionService{
		repo:        repo,
		batchRepo:   batchRepo,
		storage:     storage,
		aiService:   aiService,
		dictService: dictService,
		aiQueue:     make(chan AIQueueJob, 100),
	}

	go s.startAIWorker()
	return s
}

// startAIWorker arka planda kuyruktaki fotoğrafları LLM ile sırayla inceler
func (s *SubmissionService) startAIWorker() {
	for job := range s.aiQueue {
		log.Printf("[AI] Analiz başladı: ID=%s İşaret=%s", job.SubmissionID, job.SignLabel)

		// Dosyayı oku - önce local path dene, yoksa URL'den oku
		var imgBytes []byte
		var err error
		if job.LocalPath != "" {
			imgBytes, err = os.ReadFile(job.LocalPath)
		}
		if err != nil || len(imgBytes) == 0 {
			log.Printf("[AI] Görsel okunamadı (%s): %v", job.LocalPath, err)
			// AI sonucu olmadan draft olarak bırak, kullanıcı görebilir
			continue
		}

		if s.aiService == nil {
			log.Println("[AI] AIService yapılandırılmamış")
			continue
		}

		result, err := s.aiService.ValidateSignPhoto(context.Background(), job.SignLabel, imgBytes)
		if err != nil {
			log.Printf("[AI] Analiz hatası (%s): %v", job.SubmissionID, err)
			result = &models.AIValidationResult{
				Passed:     false,
				Confidence: 50,
				Reasoning:  fmt.Sprintf("Analiz sırasında hata oluştu: %v", err),
			}
		}

		// Veritabanında ai_validation_result güncelle, status draft'ta kalır
		if err := s.repo.UpdateAIValidationResult(context.Background(), job.SubmissionID, result); err != nil {
			log.Printf("[AI] DB güncelleme hatası (%s): %v", job.SubmissionID, err)
		} else {
			log.Printf("[AI] Tamamlandı: ID=%s Skor=%d Geçti=%v", job.SubmissionID, result.Confidence, result.Passed)
		}
	}
}

const MaxPhotosPerBatch = 12

// UploadPhoto kullanıcının fotoğrafını taslak pakete kaydeder - hakeme göndermez
func (s *SubmissionService) UploadPhoto(ctx context.Context, userID, signLabel, dominantHand string, file multipart.File, header *multipart.FileHeader, _ *models.AIValidationResult) (*models.Submission, error) {
	rawLabel := strings.TrimSpace(signLabel)
	if rawLabel == "" {
		return nil, errors.New("lütfen yaptığınız işaretin etiketini sözlük listesinden seçiniz")
	}

	label, valid := s.dictService.ValidateLabel(rawLabel)
	if !valid {
		return nil, errors.New("seçilen işaret etiketi sözlük listesinde bulunamadı. Lütfen listeden geçerli bir kelime seçiniz")
	}

	// Kelime yönetici tarafından pasife alınmış mı veya kotası dolmuş mu kontrol et
	if err := s.repo.CheckSignLabelAvailability(ctx, label); err != nil {
		return nil, err
	}

	if file == nil || header == nil {
		return nil, errors.New("lütfen yüklenecek bir fotoğraf seçiniz")
	}

	// Mevcut taslak paketi getir veya yeni oluştur
	batch, err := s.batchRepo.GetOrCreateDraftBatch(ctx, userID, MaxPhotosPerBatch)
	if err != nil {
		return nil, fmt.Errorf("paket oluşturulamadı: %w", err)
	}

	// Paket dolu mu kontrol et
	if batch.PhotoCount >= batch.MaxPhotos {
		return nil, fmt.Errorf("mevcut paket kotası doldu (%d/%d). Yeni paket ancak hakem mevcut paketteki fotoğrafların tamamını değerlendirdikten sonra açılacaktır", batch.PhotoCount, batch.MaxPhotos)
	}

	// Fotoğrafı kaydet
	imageURL, err := s.storage.SaveImage(file, header)
	if err != nil {
		return nil, err
	}

	hand := strings.TrimSpace(dominantHand)
	if hand != "left" && hand != "both" {
		hand = "right"
	}

	// Veritabanı kaydı oluştur - status: draft (henüz hakeme gitmez)
	sub := models.Submission{
		UserID:       userID,
		SignLabel:    label,
		DominantHand: hand,
		ImageURL:     imageURL,
		Status:       models.StatusDraft,
	}

	// batch_id ile kaydet
	if err := s.repo.CreateSubmissionInBatch(ctx, &sub, batch.ID); err != nil {
		return nil, err
	}

	// Paket fotoğraf sayısını güncelle
	_ = s.batchRepo.UpdateBatchPhotoCount(ctx, batch.ID)

	// AI analizini arka planda kuyruğa al
	if s.aiService != nil {
		localPath := s.storage.GetLocalPath(imageURL)
		select {
		case s.aiQueue <- AIQueueJob{
			SubmissionID: sub.ID,
			SignLabel:    sub.SignLabel,
			LocalPath:    localPath,
			ImageURL:     imageURL,
		}:
			log.Printf("[AI] Kuyruğa alındı: ID=%s (%s)", sub.ID, sub.SignLabel)
		default:
			log.Printf("[AI] Kuyruk dolu, analize alınamadı: ID=%s", sub.ID)
		}
	}

	return &sub, nil
}

// GetDictionaryMetaForContributor katılımcı için acil veri bekleyen ve kotası dolmuş/pasif kelimeleri getirir
func (s *SubmissionService) GetDictionaryMetaForContributor(ctx context.Context) ([]models.SignTaskItem, []string, int, error) {
	return s.repo.GetDictionaryMetaForContributor(ctx)
}

// GetCurrentBatch kullanıcının mevcut taslak paketini fotoğraflarıyla getirir
func (s *SubmissionService) GetCurrentBatch(ctx context.Context, userID string) (*models.BatchWithSubmissions, error) {
	return s.batchRepo.GetBatchWithSubmissions(ctx, userID)
}

// SubmitBatch kullanıcının taslak paketini hakeme gönderir
func (s *SubmissionService) SubmitBatch(ctx context.Context, batchID, userID string) error {
	return s.batchRepo.SubmitBatch(ctx, batchID, userID)
}

// GetUserBatches kullanıcının tüm paketlerini listeler
func (s *SubmissionService) GetUserBatches(ctx context.Context, userID string) ([]models.SubmissionBatch, error) {
	return s.batchRepo.GetUserBatches(ctx, userID)
}

// GetMySubmissions kullanıcının tüm yüklemelerini döner (geriye uyumluluk için)
func (s *SubmissionService) GetMySubmissions(ctx context.Context, userID string) ([]models.Submission, error) {
	return s.repo.GetSubmissionsByUserID(ctx, userID)
}

// GetUserStats kullanıcının yükleme istatistiklerini hesaplar
func (s *SubmissionService) GetUserStats(ctx context.Context, userID string) (*models.UserStatsResponse, error) {
	return s.repo.GetUserStats(ctx, userID)
}

// DeleteSubmission kullanıcının taslak paketindeki bir fotoğrafı siler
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
	if sub.Status == models.StatusPending {
		return errors.New("paketi hakeme gönderdikten sonra fotoğraf silinemez. Paket inceleme aşamasındadır")
	}

	if err := s.repo.DeleteSubmission(ctx, id); err != nil {
		return fmt.Errorf("veritabanından silinemedi: %w", err)
	}

	// Paket sayısını güncelle
	if sub.BatchID != nil {
		_ = s.batchRepo.UpdateBatchPhotoCount(ctx, *sub.BatchID)
	}

	_ = s.storage.DeleteImage(sub.ImageURL)
	return nil
}

// GetBatchByID belirli bir paketi ve içindeki fotoğrafları getirir
func (s *SubmissionService) GetBatchByID(ctx context.Context, batchID, userID string) (*models.BatchWithSubmissions, error) {
	return s.batchRepo.GetBatchByIDWithSubmissions(ctx, batchID, userID)
}

// ConfirmSubmission kullanıcının düşük LLM skorlu fotoğrafı "Sakla" diyerek pakette tutmasını onaylar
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
			Confidence:    50,
			QualityScore:  50,
			UserConfirmed: true,
			Reasoning:     "Kullanıcı tarafından pakette saklandı.",
		}
	} else {
		sub.AIValidationResult.UserConfirmed = true
	}

	if err := s.repo.UpdateAIValidationResult(ctx, id, sub.AIValidationResult); err != nil {
		return nil, fmt.Errorf("onay kaydedilemedi: %w", err)
	}

	return sub, nil
}

