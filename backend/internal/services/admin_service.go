package services

import (
	"context"
	"errors"
	"strings"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/repository"
	"isaretle-iletisim/backend/internal/security"
)

// AdminService yönetici yetkili iş kurallarını barındırır
type AdminService struct {
	userRepo *repository.UserRepository
}

// NewAdminService yeni bir AdminService oluşturur
func NewAdminService(userRepo *repository.UserRepository) *AdminService {
	return &AdminService{userRepo: userRepo}
}

// CreateReferee yönetici tarafından yeni bir hakem hesabı oluşturur
func (s *AdminService) CreateReferee(ctx context.Context, req models.CreateRefereeRequest) (*models.RefereeResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fullName := strings.TrimSpace(req.FullName)

	// Validasyon kontrolleri
	if email == "" || !strings.Contains(email, "@") {
		return nil, errors.New("geçerli bir e-posta adresi giriniz")
	}
	if fullName == "" {
		return nil, errors.New("ad ve soyad alanı boş bırakılamaz")
	}
	if len(req.Password) < 6 {
		return nil, errors.New("şifre en az 6 karakter olmalıdır")
	}

	// Mükerrer e-posta kontrolü
	exists, err := s.userRepo.EmailExists(ctx, email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.New("bu e-posta adresi zaten kullanımda")
	}

	// Şifreyi bcrypt ile hash'le
	hashed, err := security.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	// Hakem varlığını oluştur (Rolü zorunlu olarak referee atanır)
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

// ListReferees sistemde kayıtlı tüm hakemleri listeler
func (s *AdminService) ListReferees(ctx context.Context) ([]models.RefereeResponse, error) {
	users, err := s.userRepo.GetUsersByRole(ctx, models.RoleReferee)
	if err != nil {
		return nil, err
	}

	referees := make([]models.RefereeResponse, len(users))
	for i, u := range users {
		referees[i] = models.RefereeResponse{
			ID:        u.ID,
			Email:     u.Email,
			FullName:  u.FullName,
			Role:      u.Role,
			IsActive:  u.IsActive,
			CreatedAt: u.CreatedAt,
		}
	}

	return referees, nil
}
