package routing

import (
	"fmt"
	"sort"
	"strings"

	"code-routing/internal/domain"
)

// QueryRequest routes one question or an ad-hoc request to evidence.
type QueryRequest struct {
	QuestionID string   `json:"question_id,omitempty"`
	Service    string   `json:"service,omitempty"`
	Language   string   `json:"language,omitempty"`
	Symbol     string   `json:"symbol,omitempty"`
	Keywords   []string `json:"keywords,omitempty"`
	Title      string   `json:"title,omitempty"`
}

// Route matches local mock fragments by service, then language, then
// dependency edges. Missing implementations are recorded as gaps; the
// router never guesses.
func (s *Service) Route(req QueryRequest) (*domain.QueryRecord, error) {
	s.store.Lock()
	defer s.store.Unlock()

	q, err := s.resolveQuestion(req)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	record := &domain.QueryRecord{
		ID:         nextID(&s.state.QuerySeq, "qr"),
		QuestionID: q.ID, Title: q.Title, RequestedAt: now,
		Service: q.ServiceHint, LanguageFilter: q.Language,
		Evidence: []domain.EvidenceItem{}, CrossRefs: []domain.CrossRepoHit{},
		Gaps: []domain.Gap{},
	}

	candidates := s.matchFragments(q)
	langFound := map[string]bool{}
	servicesFound := map[string]bool{}
	for _, frag := range candidates {
		repo := s.state.Repositories[frag.RepoID]
		if repo == nil || repo.Permission != domain.PermGranted {
			s.openGap(record, q, GapRepoInaccessible,
				fmt.Sprintf("fragment %s 位于仓库 %s，权限=%s，无法作为证据",
					frag.ID, frag.RepoID, safePerm(repo)))
			continue
		}
		if frag.Status != domain.CacheFresh && frag.Status != domain.CacheStale {
			s.openGap(record, q, GapCacheUnusable,
				fmt.Sprintf("片段 %s 缓存状态=%s，已不可用", frag.ID, frag.Status))
			continue
		}
		reason := matchReason(q, frag)
		record.Evidence = append(record.Evidence, domain.EvidenceItem{
			FragmentID: frag.ID, RepoID: frag.RepoID, Service: frag.Service,
			Language: frag.Language, Path: frag.Path, Symbol: frag.Symbol,
			Lines: frag.Lines, Fingerprint: frag.Fingerprint, MatchReason: reason,
		})
		langFound[frag.Language] = true
		servicesFound[frag.Service] = true
	}

	s.attachCrossRefs(record, q)
	s.buildCoverage(record, q, langFound, servicesFound)

	if len(record.Evidence) == 0 {
		s.openGap(record, q, GapNoImplementation,
			"本地 mock 中找不到任何可核对的实现，按规则不猜测")
	}
	s.state.Queries = append(s.state.Queries, *record)
	if err := s.persist(); err != nil {
		return nil, err
	}
	return record, nil
}

// Gap reason codes.
const (
	GapNoImplementation = "implementation_not_found"
	GapRepoInaccessible = "repository_inaccessible"
	GapCacheUnusable    = "cache_unusable"
	GapTargetMissing    = "cross_repo_target_missing"
	GapLanguageMissing  = "language_not_covered"
)

func safePerm(repo *domain.Repository) string {
	if repo == nil {
		return "unknown"
	}
	return repo.Permission
}

func (s *Service) resolveQuestion(req QueryRequest) (domain.Question, error) {
	if req.QuestionID != "" {
		q, ok := s.state.Questions[req.QuestionID]
		if !ok {
			return domain.Question{}, fmt.Errorf("question %s not found", req.QuestionID)
		}
		return q, nil
	}
	if req.Service == "" && req.Symbol == "" && len(req.Keywords) == 0 {
		return domain.Question{}, fmt.Errorf("query needs service, symbol or keywords")
	}
	return domain.Question{
		ID: "adhoc", Title: req.Title, ServiceHint: req.Service,
		Language: req.Language, Symbol: req.Symbol, Keywords: req.Keywords,
	}, nil
}

func (s *Service) matchFragments(q domain.Question) []*domain.Fragment {
	var out []*domain.Fragment
	for _, frag := range s.state.Fragments {
		if q.ServiceHint != "" && !strings.EqualFold(frag.Service, q.ServiceHint) {
			continue
		}
		if q.Language != "" && !strings.EqualFold(frag.Language, q.Language) {
			continue
		}
		if q.Symbol != "" && !strings.EqualFold(frag.Symbol, q.Symbol) {
			continue
		}
		if len(q.Keywords) > 0 && !keywordHit(q.Keywords, frag) {
			continue
		}
		out = append(out, frag)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func keywordHit(keywords []string, frag *domain.Fragment) bool {
	hay := strings.ToLower(frag.Symbol + " " + frag.Path + " " + frag.Content)
	for _, kw := range keywords {
		if strings.Contains(hay, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

func matchReason(q domain.Question, frag *domain.Fragment) string {
	parts := []string{}
	if q.ServiceHint != "" {
		parts = append(parts, "service="+frag.Service)
	}
	if q.Language != "" {
		parts = append(parts, "language="+frag.Language)
	}
	if q.Symbol != "" && strings.EqualFold(q.Symbol, frag.Symbol) {
		parts = append(parts, "symbol="+frag.Symbol)
	}
	if len(q.Keywords) > 0 {
		parts = append(parts, "keyword_match")
	}
	return strings.Join(parts, ",")
}
