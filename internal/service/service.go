// Package service holds the tenant-scoped, in-memory personalization service:
// deterministic mock seed loading, memory-version trajectory, explanation
// reasons with synchronous invalidation, ranking and snapshot orchestration.
package service

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
	"sync"
	"time"

	"prefexplain/internal/domain"
	"prefexplain/internal/ranker"
)

// MockFile is the embedded mock/ranker.json shape.
type MockFile struct {
	Engine      string             `json:"engine"`
	Preferences []MockPreference   `json:"preferences"`
	Candidates  []domain.Candidate `json:"candidates"`
	Matches     []MockMatch        `json:"matches"`
}

// MockPreference is a seeded preference/memory row including its
// sensitive plaintext (kept inside the service only).
type MockPreference struct {
	ID            string `json:"id"`
	TenantID      string `json:"tenant_id"`
	Kind          string `json:"kind"`
	Tag           string `json:"tag"`
	Label         string `json:"label"`
	Version       int    `json:"version"`
	Status        string `json:"status"`
	Sensitive     bool   `json:"sensitive"`
	SensitiveText string `json:"sensitive_text"`
}

// MockMatch is a seeded contribution rule.
type MockMatch struct {
	PreferenceID string  `json:"preference_id"`
	CandidateID  string  `json:"candidate_id"`
	FactorType   string  `json:"factor_type"`
	Contrib      float64 `json:"contrib"`
	Uplift       int     `json:"uplift"`
}

var secretMarkerPattern = regexp.MustCompile(`SECRET-[A-Z0-9-]+`)

// Service is the thread-safe application core.
type Service struct {
	mu sync.RWMutex

	root  string
	nowFn func() time.Time
	runID string

	engine     string
	prefs      map[string]*domain.Preference
	candidates []domain.Candidate
	rules      []domain.Rule
	reasons    map[string]*domain.Reason
	trail      map[string][]domain.Revision
	initial    map[string]*domain.Result
}

// New creates a service rooted at root (snapshots are written under
// root/snapshots). The clock defaults to wall time and can be frozen by the
// demo for reproducible transcripts.
func New(root string) *Service {
	return &Service{
		root:    root,
		nowFn:   time.Now,
		prefs:   make(map[string]*domain.Preference),
		reasons: make(map[string]*domain.Reason),
		trail:   make(map[string][]domain.Revision),
		initial: make(map[string]*domain.Result),
	}
}

// SetClock overrides the time source (used by the deterministic demo/tests).
func (s *Service) SetClock(now func() time.Time) { s.nowFn = now }

// SetRunID pins the scenario run id printed in result headers/snapshots.
func (s *Service) SetRunID(id string) { s.runID = id }

func (s *Service) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func randomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "000000"
	}
	return hex.EncodeToString(buf)
}

// NewRunID generates a correlation id in the run-<utc compact nanos>-<hex>
// shape used by the demo transcript.
func NewRunID(now time.Time) string {
	return "run-" + now.UTC().Format("20060102T150405.000000000") + "-" + randomHex(3)
}

// ReasonID builds the stable reason identifier.
func ReasonID(tenantID, preferenceID, candidateID string) string {
	return "reason:" + tenantID + ":" + preferenceID + ":" + candidateID
}

// LoadMock parses the embedded mock JSON and seeds the service state.
func (s *Service) LoadMock(data []byte) error {
	var mock MockFile
	if err := json.Unmarshal(data, &mock); err != nil {
		return domain.NewAPIError(500, "mock_parse_failed", err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	s.engine = mock.Engine
	s.candidates = append([]domain.Candidate(nil), mock.Candidates...)

	for i := range mock.Preferences {
		mp := mock.Preferences[i]
		status := domain.PreferenceStatus(mp.Status)
		if status == "" {
			status = domain.StatusActive
		}
		s.prefs[mp.ID] = &domain.Preference{
			ID:            mp.ID,
			TenantID:      mp.TenantID,
			Kind:          mp.Kind,
			Tag:           mp.Tag,
			Label:         mp.Label,
			Version:       mp.Version,
			Status:        status,
			Sensitive:     mp.Sensitive,
			SensitiveText: mp.SensitiveText,
		}
	}
	for _, match := range mock.Matches {
		s.rules = append(s.rules, domain.Rule{
			PreferenceID: match.PreferenceID,
			CandidateID:  match.CandidateID,
			FactorType:   match.FactorType,
			Contrib:      match.Contrib,
			Uplift:       match.Uplift,
		})
		pref, ok := s.prefs[match.PreferenceID]
		if !ok {
			continue
		}
		id := ReasonID(pref.TenantID, pref.ID, match.CandidateID)
		created := s.now()
		s.reasons[id] = &domain.Reason{
			ID:           id,
			TenantID:     pref.TenantID,
			PreferenceID: pref.ID,
			CandidateID:  match.CandidateID,
			FactorType:   match.FactorType,
			Status:       domain.ReasonActive,
			CreatedAt:    created,
		}
	}

	tenants := make(map[string]bool)
	for _, pref := range s.prefs {
		tenants[pref.TenantID] = true
	}
	for tenantID := range tenants {
		versions := s.versionsLocked(tenantID)
		s.trail[tenantID] = []domain.Revision{{
			Revision: 1,
			At:       s.now(),
			Action:   "seed",
			Versions: versions,
		}}
		result := s.rankLocked(tenantID)
		s.initial[tenantID] = result
	}
	return nil
}

// PreferenceCount returns the total seeded preference rows (all tenants).
func (s *Service) PreferenceCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.prefs)
}

// Preferences returns the tenant's preference rows sorted by id. Sensitive
// plaintext is never present in the returned DTO.
func (s *Service) Preferences(tenantID string) []domain.Preference {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.Preference
	for _, pref := range s.prefs {
		if pref.TenantID == tenantID {
			out = append(out, *pref)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) prefLocked(tenantID, preferenceID string) (*domain.Preference, error) {
	pref, ok := s.prefs[preferenceID]
	if !ok || pref.TenantID != tenantID {
		return nil, domain.NewAPIError(404, "preference_not_found",
			"preference "+preferenceID+" not found in tenant "+tenantID)
	}
	return pref, nil
}

// MemoryVersions returns preference id -> current version for one tenant.
func (s *Service) MemoryVersions(tenantID string) map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.versionsLocked(tenantID)
}

func (s *Service) versionsLocked(tenantID string) map[string]int {
	versions := make(map[string]int)
	for _, pref := range s.prefs {
		if pref.TenantID == tenantID {
			versions[pref.ID] = pref.Version
		}
	}
	return versions
}

// Trail returns the append-only memory version trajectory for a tenant.
func (s *Service) Trail(tenantID string) []domain.Revision {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Revision(nil), s.trail[tenantID]...)
}

// InitialResult returns the seeded v1 all-active ranking for a tenant.
func (s *Service) InitialResult(tenantID string) (*domain.Result, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result, ok := s.initial[tenantID]
	if !ok {
		return nil, domain.NewAPIError(404, "tenant_not_found", "unknown tenant "+tenantID)
	}
	return result, nil
}

// Results computes the current personalized ranking for a tenant.
func (s *Service) Results(tenantID string) (*domain.Result, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.trail[tenantID]; !ok {
		return nil, domain.NewAPIError(404, "tenant_not_found", "unknown tenant "+tenantID)
	}
	return s.rankLocked(tenantID), nil
}

func (s *Service) rankLocked(tenantID string) *domain.Result {
	prefs := make([]domain.Preference, 0, len(s.prefs))
	for _, pref := range s.prefs {
		prefs = append(prefs, *pref)
	}
	runID := s.runID
	if runID == "" {
		runID = NewRunID(s.now())
	}
	revision := len(s.trail[tenantID])
	return ranker.Rank(tenantID, runID, s.now(), revision,
		s.versionsLocked(tenantID), prefs, s.candidates, s.rules, ranker.DefaultConfig)
}

// Reasons returns reason records for a tenant, optionally filtered by status.
func (s *Service) Reasons(tenantID, status string) []domain.Reason {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.Reason
	for _, reason := range s.reasons {
		if reason.TenantID != tenantID {
			continue
		}
		if status != "" && string(reason.Status) != status {
			continue
		}
		out = append(out, *reason)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PrivacyTokens returns plaintext tokens that must never appear in a
// tenant's responses or snapshots: every sensitive memory text/marker and
// every identifier belonging to other tenants.
func (s *Service) PrivacyTokens(tenantID string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := make(map[string]bool)
	var tokens []string
	add := func(token string) {
		if token == "" || seen[token] {
			return
		}
		seen[token] = true
		tokens = append(tokens, token)
	}
	for _, pref := range s.prefs {
		if pref.Sensitive && pref.SensitiveText != "" {
			add(pref.SensitiveText)
			for _, marker := range secretMarkerPattern.FindAllString(pref.SensitiveText, -1) {
				add(marker)
			}
		}
		if pref.TenantID != tenantID {
			add(pref.ID)
			add(pref.TenantID)
		}
	}
	return tokens
}
