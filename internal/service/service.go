// Package service coordinates review-gated writes to long-term memory.
package service

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"memoryreview/internal/domain"
	"memoryreview/internal/mock"
	"memoryreview/internal/store"
)

// ServiceVersion is exposed by the HTTP layer.
const ServiceVersion = "1.0.0"

// ReviewItem is the reviewer-facing projection shared with the HTTP layer.
type ReviewItem = domain.ReviewItem

// Stable errors used for HTTP status mapping.
var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
	ErrConflict = errors.New("review conflict")
)

// CandidateInput proposes a preference, including its provenance and purpose.
type CandidateInput struct {
	UserID            string           `json:"user_id"`
	MemoryKey         string           `json:"memory_key"`
	Content           string           `json:"content"`
	Source            domain.SourceRef `json:"source"`
	Purpose           string           `json:"purpose"`
	Sensitivity       string           `json:"sensitivity,omitempty"`
	SensitivityLevel  string           `json:"sensitivity_level,omitempty"`
	Ambiguous         bool             `json:"ambiguous,omitempty"`
	AmbiguityReason   string           `json:"ambiguity_reason,omitempty"`
	ProposedExpiresAt time.Time        `json:"proposed_expires_at,omitempty"`
	ExpiresAt         time.Time        `json:"expires_at,omitempty"`
}

// DecisionInput captures a human approval or rejection.
type DecisionInput struct {
	ReviewerID string    `json:"reviewer_id"`
	Decision   string    `json:"decision"`
	Comment    string    `json:"comment"`
	ExpiresAt  time.Time `json:"expires_at,omitempty"`
}

// VerificationInput records the two checks required after a rejection.
type VerificationInput struct {
	ReviewerID     string `json:"reviewer_id"`
	SourceVerified bool   `json:"source_verified"`
	DiffVerified   bool   `json:"diff_verified"`
	Note           string `json:"note,omitempty"`
}

// DecisionResult is returned for approvals and rejections.
type DecisionResult struct {
	Candidate      ReviewItem             `json:"candidate"`
	Memory         *domain.Memory         `json:"memory,omitempty"`
	Review         domain.ReviewRecord    `json:"review"`
	InvalidatedIDs []string               `json:"invalidated_ids"`
	Quarantined    []domain.Quarantine    `json:"quarantined"`
	Archived       []domain.ArchiveRecord `json:"archived,omitempty"`
}

// Service owns the review state and serializes every write through one mutex.
type Service struct {
	mu       sync.Mutex
	store    *store.FileStore
	state    *domain.State
	archives []domain.ArchiveRecord
	mock     *mock.Provider
	now      func() time.Time
}

// Option customizes service construction.
type Option func(*serviceOptions)

type serviceOptions struct {
	now      func() time.Time
	mock     *mock.Provider
	mockPath string
}

// WithClock injects a deterministic clock for tests.
func WithClock(now func() time.Time) Option {
	return func(options *serviceOptions) { options.now = now }
}

// WithMock replaces the built-in local fuzzy preference provider.
func WithMock(provider *mock.Provider) Option {
	return func(options *serviceOptions) { options.mock = provider }
}

// WithMockFile loads fuzzy preferences from a local JSON file.
func WithMockFile(path string) Option {
	return func(options *serviceOptions) { options.mockPath = path }
}

// New loads durable state and prepares review-gated memory.
func New(dataDir string, options ...Option) (*Service, error) {
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		dataDir = "data"
	}
	config := serviceOptions{now: time.Now}
	for _, option := range options {
		option(&config)
	}
	if config.now == nil {
		config.now = time.Now
	}
	fileStore := store.New(dataDir)
	state, archives, err := fileStore.Load()
	if err != nil {
		return nil, err
	}
	provider := config.mock
	if provider == nil {
		provider, err = mock.NewFromFile(config.mockPath)
		if err != nil {
			return nil, err
		}
	}
	return &Service{
		store:    fileStore,
		state:    state,
		archives: archives,
		mock:     provider,
		now:      config.now,
	}, nil
}

// DataPaths reports where review state and archive JSON are written.
func (s *Service) DataPaths() (string, string) {
	return s.store.Paths()
}

func (s *Service) nextIDLocked(prefix string) string {
	id := fmt.Sprintf("%s-%06d", prefix, s.state.NextSequence)
	s.state.NextSequence++
	return id
}

func (s *Service) recordEventLocked(kind, candidateID, reviewerID, detail string) {
	s.state.Events = append(s.state.Events, domain.Event{
		ID:          s.nextIDLocked("evt"),
		Type:        kind,
		CandidateID: candidateID,
		ReviewerID:  reviewerID,
		Detail:      detail,
		At:          s.now(),
	})
}

func (s *Service) persistLocked() error {
	if err := s.store.Save(s.state, s.archives); err != nil {
		return fmt.Errorf("persist review state: %w", err)
	}
	return nil
}

func reviewItem(candidate *domain.Candidate) ReviewItem {
	return ReviewItem{
		ID:              candidate.ID,
		CandidateID:     candidate.ID,
		UserID:          candidate.UserID,
		MemoryKey:       candidate.MemoryKey,
		Content:         candidate.Content,
		Source:          candidate.Source,
		Purpose:         candidate.Purpose,
		Sensitivity:     candidate.Sensitivity,
		Queue:           candidate.Queue,
		Ambiguous:       candidate.Ambiguous,
		AmbiguityReason: candidate.AmbiguityReason,
		BaseVersion:     candidate.BaseVersion,
		Status:          candidate.Status,
		ReviewID:        candidate.ReviewID,
		ReviewComment:   candidate.ReviewComment,
		ExpiresAt:       candidate.ExpiresAt,
		QuarantineID:    candidate.QuarantineID,
		InvalidatedBy:   candidate.InvalidatedBy,
		CreatedAt:       candidate.CreatedAt,
	}
}

func cloneMemory(memory *domain.Memory) domain.Memory {
	if memory == nil {
		return domain.Memory{}
	}
	return *memory
}

func memoryValue(memory *domain.Memory) *domain.Memory {
	if memory == nil {
		return nil
	}
	value := cloneMemory(memory)
	return &value
}

func cloneArchive(record domain.ArchiveRecord) domain.ArchiveRecord {
	copied := record
	if record.Memory != nil {
		memory := cloneMemory(record.Memory)
		copied.Memory = &memory
	}
	return copied
}
