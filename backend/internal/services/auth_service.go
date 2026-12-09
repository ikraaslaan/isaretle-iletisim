package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/repository"
	"isaretle-iletisim/backend/internal/security"
)

// AuthService kimlik doğrulama iş mantığını yönetir
type AuthService struct {
	userRepo  *repository.UserRepository
	jwtSecret string
}

// NewAuthService yeni bir AuthService oluşturur
func NewAuthService(userRepo *repository.UserRepository, jwtSecret string) *AuthService {
	return &AuthService{
		userRepo:  userRepo,
		jwtSecret: jwtSecret,
	}
}

// Register yeni bir kullanıcı kaydeder (Zorunlu olarak contributor rolü atanır)
func (s *AuthService) Register(ctx context.Context, req models.RegisterRequest) (*models.AuthResponse, error) {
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
	if !req.KVKKAccepted {
		return nil, errors.New("kayıt olabilmek için KVKK Aydınlatma Metni ve Açık Rıza onayını kabul etmelisiniz")
	}

	// Mükerrer e-posta kontrolü
	exists, err := s.userRepo.EmailExists(ctx, email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.New("bu e-posta adresi zaten kullanımda")
	}

	// Şifreyi bcrypt ile güvenli hash'e çevir
	hashedPassword, err := security.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	// Kullanıcı nesnesini hazırla (Güvenlik gereği rol DAİMA contributor olur)
	user := models.User{
		Email:        email,
		PasswordHash: hashedPassword,
		FullName:     fullName,
		Role:         models.RoleContributor,
		IsActive:     true,
	}

	// Veritabanına kaydet
	if err := s.userRepo.CreateUser(ctx, &user); err != nil {
		return nil, err
	}

	// Oturum için JWT token üret (72 saatlik)
	token, err := security.GenerateToken(user.ID, user.Email, user.Role, s.jwtSecret, 72*time.Hour)
	if err != nil {
		return nil, err
	}

	return &models.AuthResponse{
		Token: token,
		User: models.UserResponse{
			ID:        user.ID,
			Email:     user.Email,
			FullName:  user.FullName,
			Role:      user.Role,
			CreatedAt: user.CreatedAt,
		},
	}, nil
}

// Login e-posta ve şifreyi kontrol eder, kullanıcının gerçek rolüyle token üretir
func (s *AuthService) Login(ctx context.Context, req models.LoginRequest) (*models.AuthResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	if email == "" || strings.TrimSpace(req.Password) == "" {
		return nil, errors.New("e-posta ve şifre zorunludur")
	}

	// Kullanıcıyı veritabanında ara
	user, err := s.userRepo.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("e-posta veya şifre hatalı")
	}

	// Önce şifre kontrolü (hesap ban/askı durumunun yetkisiz kişilere sızdırılmasını önler)
	if !security.CheckPassword(req.Password, user.PasswordHash) {
		return nil, errors.New("e-posta veya şifre hatalı")
	}

	// Hesap aktiflik ve kara liste kontrolü
	if !user.IsActive || user.BlacklistStatus == "banned" {
		return nil, errors.New("kullanıcı hesabı askıya alınmış veya engellenmiştir")
	}

	// Kullanıcının kendi gerçek rolüyle (admin, referee veya contributor) JWT üret
	token, err := security.GenerateToken(user.ID, user.Email, user.Role, s.jwtSecret, 72*time.Hour)
	if err != nil {
		return nil, err
	}

	return &models.AuthResponse{
		Token: token,
		User: models.UserResponse{
			ID:        user.ID,
			Email:     user.Email,
			FullName:  user.FullName,
			Role:      user.Role,
			CreatedAt: user.CreatedAt,
		},
	}, nil
}

// GetMe kullanıcının kimliğine göre güncel profilini döner
func (s *AuthService) GetMe(ctx context.Context, userID string) (*models.UserResponse, error) {
	user, err := s.userRepo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("kullanıcı bulunamadı")
	}
	if !user.IsActive || user.BlacklistStatus == "banned" {
		return nil, errors.New("kullanıcı hesabı askıya alınmış veya engellenmiştir")
	}

	return &models.UserResponse{
		ID:        user.ID,
		Email:     user.Email,
		FullName:  user.FullName,
		Role:      user.Role,
		CreatedAt: user.CreatedAt,
	}, nil
}
