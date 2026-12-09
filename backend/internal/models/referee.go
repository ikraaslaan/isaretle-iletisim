package models

import "time"

// ContributorBatchResponse bir kullanıcının uzman inceleme havuzundaki özet bilgisidir
type ContributorBatchResponse struct {
	UserID                  string    `json:"user_id"`
	FullName                string    `json:"full_name"`
	Email                   string    `json:"email"`
	ReputationScore         float64   `json:"reputation_score"`
	BlacklistStatus         string    `json:"blacklist_status"`
	PendingSubmissionsCount int       `json:"pending_submissions_count"`
	AssignedRefereeID       *string   `json:"assigned_referee_id,omitempty"`
	AssignedRefereeName     *string   `json:"assigned_referee_name,omitempty"`
	IsLockedToMe            bool      `json:"is_locked_to_me"`
	CreatedAt               time.Time `json:"created_at"`
}

// ReviewSubmissionRequest uzmanın fotoğrafa verdiği karar isteğidir
type ReviewSubmissionRequest struct {
	Decision string `json:"decision"` // "approved", "rejected", "irrelevant"
	Note     string `json:"note,omitempty"`
}

// SpamUserRequest uzmanın bir kullanıcıyı doğrudan spama sevk etme isteğidir
type SpamUserRequest struct {
	Reason string `json:"reason"`
}

// BlacklistVoteRequest uzmanın kara listedeki bir kullanıcıya oy verme isteğidir
type BlacklistVoteRequest struct {
	Vote   string `json:"vote"` // "ban", "forgive"
	Reason string `json:"reason,omitempty"`
}

// BlacklistUserResponse oylamadaki kara liste kullanıcısının detay ve oy durumudur
type BlacklistUserResponse struct {
	UserID             string       `json:"user_id"`
	FullName           string       `json:"full_name"`
	Email              string       `json:"email"`
	ReputationScore    float64      `json:"reputation_score"`
	BlacklistStatus    string       `json:"blacklist_status"`
	BlacklistedReason  string       `json:"blacklisted_reason"`
	BanVotesCount      int          `json:"ban_votes_count"`
	ForgiveVotesCount  int          `json:"forgive_votes_count"`
	TotalRefereesCount int          `json:"total_referees_count"`
	VoteThreshold      int          `json:"vote_threshold"`
	CurrentUserVote    *string      `json:"current_user_vote,omitempty"`
	Submissions        []Submission `json:"submissions,omitempty"`
}
