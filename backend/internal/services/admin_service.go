package services

import (
	"context"
	"errors"
	"math"
	"strings"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/repository"
	"isaretle-iletisim/backend/internal/security"
)

// AdminService yönetici yetkili iş kurallarını barındırır
type AdminService struct {
	userRepo    *repository.UserRepository
	adminRepo   *repository.AdminRepository
	dictService *DictionaryService
}

// NewAdminService yeni bir AdminService oluşturur
func NewAdminService(userRepo *repository.UserRepository, adminRepo *repository.AdminRepository, dictService *DictionaryService) *AdminService {
	return &AdminService{
		userRepo:    userRepo,
		adminRepo:   adminRepo,
		dictService: dictService,
	}
}

// GetOverview 1. Sekme (Genel Bakış) istatistiklerini getirir
func (s *AdminService) GetOverview(ctx context.Context) (*models.AdminOverviewResponse, error) {
	return s.adminRepo.GetOverview(ctx)
}

// GetWordsForAdmin 2. Sekme (Kelime & Görev Yönetimi) için sözlük + veritabanı kota ve görev durumlarını birleştirir
func (s *AdminService) GetWordsForAdmin(ctx context.Context, filterMode string, query string, letter string, limit int) ([]models.SignTaskItem, int, error) {
	if limit <= 0 || limit > 250 {
		limit = 100
	}

	// Eğer sadece "acil", "pasif/dolu" veya "veri toplanmış" kelimeler filtreleniyorsa doğrudan DB'den getir
	if (filterMode == "urgent" || filterMode == "disabled" || filterMode == "active_data") && strings.TrimSpace(letter) == "" {
		list, err := s.adminRepo.GetSignProgressList(ctx, filterMode, query, limit)
		return list, len(list), err
	}

	// Sözlük üzerinde arama yap ve DB'deki kota/onay durumu ile birleştir
	settingsMap, defaultQuota, err := s.adminRepo.GetSignSettingsMap(ctx)
	if err != nil {
		return nil, 0, err
	}

	var result []models.SignTaskItem
	normQuery := strings.TrimSpace(query)
	normLetter := strings.TrimSpace(letter)

	// Arama veya harf seçimi yoksa önce DB'de kaydı/gönderisi olanları en üstte göster, kalanını sözlükten tamamla
	if normQuery == "" && (normLetter == "" || normLetter == "TÜMÜ") {
		dbItems, _ := s.adminRepo.GetSignProgressList(ctx, "all", "", limit)
		seen := make(map[string]bool)
		for _, item := range dbItems {
			up := toTurkishUpper(item.SignLabel)
			seen[up] = true
			result = append(result, item)
		}

		if s.dictService != nil && len(result) < limit {
			dictRes := s.dictService.Search("", "", limit)
			for _, w := range dictRes.Items {
				if len(result) >= limit {
					break
				}
				up := toTurkishUpper(w)
				if seen[up] {
					continue
				}
				seen[up] = true
				result = append(result, models.SignTaskItem{
					SignLabel:   up,
					TargetQuota: defaultQuota,
				})
			}
			return result, dictRes.Total, nil
		}
		return result, len(result), nil
	}

	if s.dictService == nil {
		list, err := s.adminRepo.GetSignProgressList(ctx, filterMode, normQuery, limit)
		return list, len(list), err
	}

	dictRes := s.dictService.Search(normQuery, normLetter, limit)
	for _, w := range dictRes.Items {
		up := toTurkishUpper(w)
		if existing, ok := settingsMap[up]; ok {
			existing.SignLabel = up
			if filterMode == "urgent" && !existing.IsUrgent {
				continue
			}
			if filterMode == "disabled" && !existing.IsDisabled && !existing.IsQuotaFull {
				continue
			}
			if filterMode == "active_data" && existing.TotalCount == 0 {
				continue
			}
			result = append(result, existing)
		} else {
			if filterMode == "urgent" || filterMode == "disabled" || filterMode == "active_data" {
				continue
			}
			result = append(result, models.SignTaskItem{
				SignLabel:   up,
				TargetQuota: defaultQuota,
				ProgressPct: 0,
			})
		}
	}

	if result == nil {
		result = []models.SignTaskItem{}
	}
	return result, dictRes.Total, nil
}

// UpdateWordSetting 2. Sekmede bir kelimenin kota, pasiflik ve acil görev durumunu günceller
func (s *AdminService) UpdateWordSetting(ctx context.Context, req models.UpdateSignSettingRequest) (*models.SignTaskItem, error) {
	if s.dictService != nil {
		if canonical, ok := s.dictService.ValidateLabel(req.SignLabel); ok {
			req.SignLabel = canonical
		} else {
			req.SignLabel = toTurkishUpper(req.SignLabel)
		}
	} else {
		req.SignLabel = toTurkishUpper(req.SignLabel)
	}
	if req.TargetQuota <= 0 {
		req.TargetQuota = 1000
	}
	item, err := s.adminRepo.UpsertSignSetting(ctx, req)
	if err != nil {
		return nil, err
	}
	item.ProgressPct = math.Min(100, math.Round((float64(item.ArchivedCount)*1000.0)/float64(item.TargetQuota))/10.0)
	return item, nil
}

// CreateReferee yönetici tarafından yeni bir uzman hesabı oluşturur
func (s *AdminService) CreateReferee(ctx context.Context, req models.CreateRefereeRequest) (*models.RefereeResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fullName := strings.TrimSpace(req.FullName)

	if email == "" || !strings.Contains(email, "@") {
		return nil, errors.New("geçerli bir e-posta adresi giriniz")
	}
	if fullName == "" {
		return nil, errors.New("ad ve soyad alanı boş bırakılamaz")
	}
	if len(req.Password) < 6 {
		return nil, errors.New("şifre en az 6 karakter olmalıdır")
	}

	exists, err := s.userRepo.EmailExists(ctx, email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.New("bu e-posta adresi zaten kullanımda")
	}

	hashed, err := security.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	user := models.User{
		Email:        email,
		PasswordHash: hashed,
		FullName:     fullName,
		Role:         models.RoleReferee,
		IsActive:     true,
	}

	if err := s.userRepo.CreateUser(ctx, &user); err != nil {
		return nil, err
	}

	return &models.RefereeResponse{
		ID:        user.ID,
		Email:     user.Email,
		FullName:  user.FullName,
		Role:      user.Role,
		IsActive:  user.IsActive,
		CreatedAt: user.CreatedAt,
	}, nil
}

// ListReferees sistemde kayıtlı tüm uzmanları performans, bias ve zimmet bilgileriyle listeler
func (s *AdminService) ListReferees(ctx context.Context) ([]models.RefereePerformanceItem, error) {
	return s.adminRepo.GetRefereesWithPerformance(ctx)
}

// UpdateRefereeStatus uzman yetkisini dondurur veya aktifleştirir
func (s *AdminService) UpdateRefereeStatus(ctx context.Context, refereeID string, isActive bool) error {
	return s.adminRepo.UpdateRefereeStatus(ctx, refereeID, isActive)
}

// ForceUnlockBatch takılı kalan kullanıcı paket zimmetini çözer
func (s *AdminService) ForceUnlockBatch(ctx context.Context, contributorID string) error {
	return s.adminRepo.ForceUnlockBatch(ctx, contributorID)
}

// ForceUnlockAllOverdue 72 saati aşan tüm zimmetleri topluca çözer
func (s *AdminService) ForceUnlockAllOverdue(ctx context.Context) (int64, error) {
	return s.adminRepo.ForceUnlockAllOverdue(ctx)
}

// GetUsersForModeration 4. Sekme (Kullanıcılar & Moderasyon) listesini getirir
func (s *AdminService) GetUsersForModeration(ctx context.Context, filter string, search string) ([]models.AdminUserModerationItem, models.SystemSettings, error) {
	settings, _ := s.adminRepo.GetSystemSettings(ctx)
	users, err := s.adminRepo.GetUsersForModeration(ctx, filter, search)
	return users, settings, err
}

// ModerateUser yöneticinin doğrudan müdahale (Admin Overrule) kararını uygular
func (s *AdminService) ModerateUser(ctx context.Context, userID string, req models.AdminModerateUserRequest) error {
	return s.adminRepo.ModerateUser(ctx, userID, req.Action, req.Reason)
}

// UpdateSystemSettings dinamik jüri motoru ve sistem kota ayarlarını günceller
func (s *AdminService) UpdateSystemSettings(ctx context.Context, req models.UpdateJurySettingsRequest) (models.SystemSettings, error) {
	return s.adminRepo.UpdateSystemSettings(ctx, req)
}

// GetDataPool 5. Sekme (Veri Havuzu & Kalıcı Arşiv Paketleri) verilerini getirir
func (s *AdminService) GetDataPool(ctx context.Context, signLabel, filterMode, dominantHand, refereeID string, limit int) (*models.AdminDataPoolResponse, error) {
	return s.adminRepo.GetDataPool(ctx, signLabel, filterMode, dominantHand, refereeID, limit)
}

// ArchiveSignPackage 5. Sekmede uzmanın onayladığı yeni gelen fotoğrafları kalıcı arşive kaydeder
func (s *AdminService) ArchiveSignPackage(ctx context.Context, signLabel string) (int64, error) {
	return s.adminRepo.ArchiveSignPackage(ctx, signLabel)
}

// AdminReviewSubmission (geriye uyumluluk)
func (s *AdminService) AdminReviewSubmission(ctx context.Context, submissionID, adminID, decision, note string) (*models.Submission, error) {
	return s.adminRepo.AdminReviewSubmission(ctx, submissionID, adminID, decision, note)
}

// GetSubmissionsForExport CSV ve ZIP dışa aktarma için gönderileri getirir
func (s *AdminService) GetSubmissionsForExport(ctx context.Context, signLabel, status, dominantHand string) ([]models.Submission, error) {
	return s.adminRepo.GetSubmissionsForExport(ctx, signLabel, status, dominantHand)
}
