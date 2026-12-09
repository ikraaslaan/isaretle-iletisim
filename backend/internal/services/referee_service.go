package services

import (
	"context"
	"errors"
	"strings"

	"isaretle-iletisim/backend/internal/models"
	"isaretle-iletisim/backend/internal/repository"
)

// RefereeService uzman değerlendirme iş kurallarını yönetir
type RefereeService struct {
	repo *repository.RefereeRepository
}

// NewRefereeService yeni bir RefereeService örneği oluşturur
func NewRefereeService(repo *repository.RefereeRepository) *RefereeService {
	return &RefereeService{repo: repo}
}

// GetPendingBatches incelenmeyi bekleyen kullanıcı havuzunu getirir
func (s *RefereeService) GetPendingBatches(ctx context.Context, refereeID string) ([]models.ContributorBatchResponse, error) {
	return s.repo.GetPendingContributorBatches(ctx, refereeID)
}

// ClaimBatch bir kullanıcının fotoğraflarını incelemek üzere uzmana rezerve eder
func (s *RefereeService) ClaimBatch(ctx context.Context, contributorID, refereeID string) error {
	if strings.TrimSpace(contributorID) == "" {
		return errors.New("geçersiz kullanıcı ID")
	}
	return s.repo.ClaimContributorBatch(ctx, contributorID, refereeID)
}

// ReleaseBatch uzmanın incelediği kullanıcının kilidini kaldırıp havuza geri bırakmasını sağlar
func (s *RefereeService) ReleaseBatch(ctx context.Context, contributorID, refereeID string) error {
	return s.repo.ReleaseContributorBatch(ctx, contributorID, refereeID)
}

// GetBatchSubmissions uzmanın incelediği kullanıcının detayını ve bekleyen fotoğraflarını getirir
func (s *RefereeService) GetBatchSubmissions(ctx context.Context, contributorID, requestingRefereeID string) (*models.User, []models.Submission, error) {
	return s.repo.GetContributorSubmissionsForReview(ctx, contributorID, requestingRefereeID)
}

// ReviewSubmission fotoğrafa karar verir (+0.25 Onay, 0 Red, -10 Alakasız)
func (s *RefereeService) ReviewSubmission(ctx context.Context, submissionID, refereeID, decision, note string) (*models.Submission, float64, error) {
	dec := strings.ToLower(strings.TrimSpace(decision))
	if dec != "approved" && dec != "rejected" && dec != "irrelevant" {
		return nil, 0, errors.New("karar yalnızca 'approved', 'rejected' veya 'irrelevant' olabilir")
	}
	return s.repo.ReviewSubmission(ctx, submissionID, refereeID, dec, strings.TrimSpace(note))
}

// FlagUserAsSpam uzmanın bir kullanıcıyı doğrudan spama sevk etmesini sağlar
func (s *RefereeService) FlagUserAsSpam(ctx context.Context, contributorID, refereeID, reason string) error {
	r := strings.TrimSpace(reason)
	if r == "" {
		return errors.New("lütfen spama sevk etme gerekçenizi belirtiniz")
	}
	return s.repo.FlagUserAsSpam(ctx, contributorID, refereeID, r)
}

// GetBlacklistedUsers oylamadaki kara liste kullanıcılarını getirir
func (s *RefereeService) GetBlacklistedUsers(ctx context.Context, refereeID string) ([]models.BlacklistUserResponse, error) {
	return s.repo.GetBlacklistedUsers(ctx, refereeID)
}

// VoteBlacklist uzmanın kara listedeki bir kullanıcı için oy kullanmasını sağlar
func (s *RefereeService) VoteBlacklist(ctx context.Context, contributorID, refereeID, vote, reason string) error {
	v := strings.ToLower(strings.TrimSpace(vote))
	if v != "ban" && v != "forgive" {
		return errors.New("oy yalnızca 'ban' (sistemden at) veya 'forgive' (affet) olabilir")
	}
	return s.repo.VoteBlacklist(ctx, contributorID, refereeID, v, strings.TrimSpace(reason))
}
