package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"strings"
	"time"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/repository"
	"isaretle-iletisim/backend/internal/storage"
)

// AIQueueJob arka planda asenkron işlenecek yapay zeka analiz işidir
type AIQueueJob struct {
	SubmissionID string
	SignLabel    string
	MediaType    string
	MediaRef     string   // Fotoğraf veya video kapak görseli referansı (/uploads/... veya r2://...)
	ImageURL     string
	FrameBytes   [][]byte // Video analizinde bellekteki 3 örnek kare (disk çöpü oluşturmaz)
}

// SubmissionService fotoğraf yükleme iş kurallarını ve arka plan yapay zeka kuyruğunu yönetir
type SubmissionService struct {
	repo        *repository.SubmissionRepository
	batchRepo   *repository.BatchRepository
	storage     storage.MediaStorage
	aiService   *AIService
	dictService *DictionaryService
	aiQueue     chan AIQueueJob
}

// NewSubmissionService yeni bir SubmissionService örneği oluşturur ve arka plan işçisini başlatır
func NewSubmissionService(repo *repository.SubmissionRepository, batchRepo *repository.BatchRepository, mediaStorage storage.MediaStorage, aiService *AIService, dictService *DictionaryService) *SubmissionService {
	s := &SubmissionService{
		repo:        repo,
		batchRepo:   batchRepo,
		storage:     mediaStorage,
		aiService:   aiService,
		dictService: dictService,
		aiQueue:     make(chan AIQueueJob, 100),
	}

	go s.startAIWorker()
	return s
}

// startAIWorker arka planda kuyruktaki fotoğraf ve videoları LLM ile sırayla inceler
func (s *SubmissionService) startAIWorker() {
	for job := range s.aiQueue {
		log.Printf("[AI] Analiz başladı: ID=%s Tür=%s İşaret=%s", job.SubmissionID, job.MediaType, job.SignLabel)

		if s.aiService == nil {
			log.Println("[AI] AIService yapılandırılmamış")
			continue
		}

		readCtx, cancelRead := context.WithTimeout(context.Background(), 30*time.Second)
		var result *models.AIValidationResult
		var err error

		if job.MediaType == models.MediaTypeVideo {
			frames := job.FrameBytes
			// İstemci 3 kare yollamadıysa kapak görselinden yedek kare oku (yerel disk veya R2)
			if len(frames) == 0 && job.MediaRef != "" {
				if thumbBytes, readErr := s.storage.ReadBytes(readCtx, job.MediaRef); readErr == nil && len(thumbBytes) > 0 {
					frames = [][]byte{thumbBytes}
				}
			}
			cancelRead()
			if len(frames) == 0 {
				log.Printf("[AI] Video analiz kareleri bulunamadı (%s)", job.SubmissionID)
				continue
			}
			result, err = s.aiService.ValidateSignVideo(context.Background(), job.SignLabel, frames)
		} else {
			// Fotoğraf analiz akışı (yerel disk veya R2'den oku)
			var imgBytes []byte
			if job.MediaRef != "" {
				imgBytes, err = s.storage.ReadBytes(readCtx, job.MediaRef)
			}
			cancelRead()
			if err != nil || len(imgBytes) == 0 {
				log.Printf("[AI] Görsel okunamadı (%s): %v", job.MediaRef, err)
				continue
			}
			result, err = s.aiService.ValidateSignPhoto(context.Background(), job.SignLabel, imgBytes)
		}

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
			log.Printf("[AI] Tamamlandı: ID=%s Tür=%s Skor=%d Geçti=%v", job.SubmissionID, job.MediaType, result.Confidence, result.Passed)
		}
	}
}

const MaxPhotosPerBatch = 12

// validateAndPrepareBatch etiket, kota ve aktif taslak paket kontrollerini ortak yürütür
func (s *SubmissionService) validateAndPrepareBatch(ctx context.Context, userID, signLabel string) (string, *models.SubmissionBatch, error) {
	rawLabel := strings.TrimSpace(signLabel)
	if rawLabel == "" {
		return "", nil, errors.New("lütfen yaptığınız işaretin etiketini sözlük listesinden seçiniz")
	}

	label, valid := s.dictService.ValidateLabel(rawLabel)
	if !valid {
		return "", nil, errors.New("seçilen işaret etiketi sözlük listesinde bulunamadı. Lütfen listeden geçerli bir kelime seçiniz")
	}

	// Kelime yönetici tarafından pasife alınmış mı veya kotası dolmuş mu kontrol et
	if err := s.repo.CheckSignLabelAvailability(ctx, label); err != nil {
		return "", nil, err
	}

	// Mevcut taslak paketi getir veya yeni oluştur
	batch, err := s.batchRepo.GetOrCreateDraftBatch(ctx, userID, MaxPhotosPerBatch)
	if err != nil {
		return "", nil, fmt.Errorf("paket oluşturulamadı: %w", err)
	}

	// Paket dolu mu kontrol et
	if batch.PhotoCount >= batch.MaxPhotos {
		return "", nil, fmt.Errorf("mevcut paket kotası doldu (%d/%d). Yeni paket ancak uzman mevcut paketteki kayıtların tamamını değerlendirdikten sonra açılacaktır", batch.PhotoCount, batch.MaxPhotos)
	}

	return label, batch, nil
}

// UploadPhoto kullanıcının fotoğrafını taslak pakete kaydeder - uzmana göndermez
func (s *SubmissionService) UploadPhoto(ctx context.Context, userID, signLabel, dominantHand string, file multipart.File, header *multipart.FileHeader, _ *models.AIValidationResult) (*models.Submission, error) {
	if file == nil || header == nil {
		return nil, errors.New("lütfen yüklenecek bir fotoğraf seçiniz")
	}

	label, batch, err := s.validateAndPrepareBatch(ctx, userID, signLabel)
	if err != nil {
		return nil, err
	}

	// Fotoğrafı kaydet (yerel disk veya Cloudflare R2)
	imageURL, err := s.storage.SaveImage(ctx, file, header)
	if err != nil {
		return nil, err
	}

	hand := strings.TrimSpace(dominantHand)
	if hand != "left" && hand != "both" {
		hand = "right"
	}

	// Veritabanı kaydı oluştur - status: draft (henüz uzmana gitmez)
	sub := models.Submission{
		UserID:       userID,
		SignLabel:    label,
		DominantHand: hand,
		MediaType:    models.MediaTypeImage,
		ImageURL:     imageURL,
		Status:       models.StatusDraft,
	}

	// batch_id ile kaydet
	if err := s.repo.CreateSubmissionInBatch(ctx, &sub, batch.ID); err != nil {
		_ = s.storage.DeleteMedia(ctx, imageURL)
		return nil, err
	}

	// Paket kayıt sayısını güncelle
	_ = s.batchRepo.UpdateBatchPhotoCount(ctx, batch.ID)

	// AI analizini arka planda kuyruğa al
	if s.aiService != nil {
		select {
		case s.aiQueue <- AIQueueJob{
			SubmissionID: sub.ID,
			SignLabel:    sub.SignLabel,
			MediaType:    models.MediaTypeImage,
			MediaRef:     imageURL,
			ImageURL:     imageURL,
		}:
			log.Printf("[AI] Kuyruğa alındı: ID=%s (%s)", sub.ID, sub.SignLabel)
		default:
			log.Printf("[AI] Kuyruk dolu, analize alınamadı: ID=%s", sub.ID)
		}
	}

	return &sub, nil
}

// UploadVideo kullanıcının çektiği/kırptığı videoyu taslak pakete kaydeder ve 3 örnek kareyi AI kuyruğuna alır
func (s *SubmissionService) UploadVideo(ctx context.Context, userID, signLabel, dominantHand string, durationMs int, videoFile multipart.File, videoHeader *multipart.FileHeader, thumbFile multipart.File, thumbHeader *multipart.FileHeader, aiFrames [][]byte) (*models.Submission, error) {
	if videoFile == nil || videoHeader == nil {
		return nil, errors.New("lütfen yüklenecek bir video kaydediniz")
	}

	if durationMs < 0 {
		durationMs = 0
	}
	if durationMs > 15000 {
		return nil, errors.New("video süresi izin verilen sınırı aşıyor")
	}

	label, batch, err := s.validateAndPrepareBatch(ctx, userID, signLabel)
	if err != nil {
		return nil, err
	}

	// Videoyu kaydet (+ sunucuda FFmpeg varsa yeniden kodla ve gerçek süreyi ölç)
	videoURL, probedDurationMs, err := s.storage.SaveVideo(ctx, videoFile, videoHeader)
	if err != nil {
		return nil, err
	}
	if probedDurationMs > 0 {
		durationMs = probedDurationMs
	}

	// Kapak görseli geldiyse kaydet
	var thumbURL *string
	if thumbFile != nil && thumbHeader != nil {
		if savedThumb, err := s.storage.SaveThumbnail(ctx, thumbFile, thumbHeader); err == nil {
			thumbURL = &savedThumb
		}
	}

	hand := strings.TrimSpace(dominantHand)
	if hand != "left" && hand != "both" {
		hand = "right"
	}

	sub := models.Submission{
		UserID:       userID,
		SignLabel:    label,
		DominantHand: hand,
		MediaType:    models.MediaTypeVideo,
		ImageURL:     videoURL,
		ThumbnailURL: thumbURL,
		DurationMs:   durationMs,
		Status:       models.StatusDraft,
	}

	if err := s.repo.CreateSubmissionInBatch(ctx, &sub, batch.ID); err != nil {
		_ = s.storage.DeleteMedia(ctx, videoURL)
		if thumbURL != nil {
			_ = s.storage.DeleteMedia(ctx, *thumbURL)
		}
		return nil, err
	}

	_ = s.batchRepo.UpdateBatchPhotoCount(ctx, batch.ID)

	// 3 örnek kare ile video ön kalite kontrolünü arka planda kuyruğa al
	if s.aiService != nil {
		thumbRef := ""
		if thumbURL != nil && *thumbURL != "" {
			thumbRef = *thumbURL
		}
		select {
		case s.aiQueue <- AIQueueJob{
			SubmissionID: sub.ID,
			SignLabel:    sub.SignLabel,
			MediaType:    models.MediaTypeVideo,
			MediaRef:     thumbRef,
			ImageURL:     videoURL,
			FrameBytes:   aiFrames,
		}:
			log.Printf("[AI] Video kuyruğa alındı: ID=%s (%s, %d kare)", sub.ID, sub.SignLabel, len(aiFrames))
		default:
			log.Printf("[AI] Kuyruk dolu, video analize alınamadı: ID=%s", sub.ID)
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

// SubmitBatch kullanıcının taslak paketini uzmana gönderir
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
		return errors.New("onaylanmış kayıtlar veri setinden silinemez")
	}
	if sub.Status == models.StatusPending {
		return errors.New("paketi uzmana gönderdikten sonra kayıt silinemez. Paket inceleme aşamasındadır")
	}
	if sub.Status != models.StatusDraft && sub.Status != models.StatusAIPending {
		return errors.New("yalnızca taslak aşamasındaki kayıtlar silinebilir")
	}

	if err := s.repo.DeleteSubmission(ctx, id); err != nil {
		return fmt.Errorf("veritabanından silinemedi: %w", err)
	}

	// Paket sayısını güncelle
	if sub.BatchID != nil {
		_ = s.batchRepo.UpdateBatchPhotoCount(ctx, *sub.BatchID)
	}

	_ = s.storage.DeleteMedia(ctx, sub.ImageURL)
	if sub.ThumbnailURL != nil && *sub.ThumbnailURL != "" {
		_ = s.storage.DeleteMedia(ctx, *sub.ThumbnailURL)
	}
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

