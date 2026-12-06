package routing

import (
	"fmt"
	"sort"
	"strings"

	"code-routing/internal/domain"
)

// attachCrossRefs expands dependency edges that touch the matched evidence
// or the queried service. Target availability is checked against repo
// permissions and cached fragments; differences are preserved as gaps.
func (s *Service) attachCrossRefs(record *domain.QueryRecord, q domain.Question) {
	evidenceRepos := map[string]bool{}
	evidenceSymbols := map[string]bool{}
	for _, ev := range record.Evidence {
		evidenceRepos[ev.RepoID] = true
		evidenceSymbols[ev.Symbol] = true
	}
	for _, ref := range s.state.References {
		related := evidenceRepos[ref.SourceRepo] || evidenceSymbols[ref.SourceSymbol]
		if !related && q.ServiceHint != "" {
			if srcRepo := s.state.Repositories[ref.SourceRepo]; srcRepo != nil &&
				strings.EqualFold(srcRepo.Service, q.ServiceHint) {
				related = true
			}
		}
		if !related {
			continue
		}
		targetRepo := s.state.Repositories[ref.TargetRepo]
		available := targetRepo != nil && targetRepo.Permission == domain.PermGranted &&
			s.hasFreshFragment(ref.TargetRepo, ref.TargetSymbol)
		hit := domain.CrossRepoHit{
			ReferenceID: ref.ID, SourceRepo: ref.SourceRepo, TargetRepo: ref.TargetRepo,
			TargetSymbol: ref.TargetSymbol, Relation: ref.Relation,
			SignatureOK: ref.SignatureOK, TargetAvailable: available, Note: ref.Note,
		}
		record.CrossRefs = append(record.CrossRefs, hit)
		if !available {
			s.openGap(record, q, GapTargetMissing,
				fmt.Sprintf("跨仓引用 %s 的目标 %s/%s 不可核对（权限或缓存缺失），差异保留",
					ref.ID, ref.TargetRepo, ref.TargetSymbol))
		}
		if !ref.SignatureOK {
			s.openGap(record, q, GapTargetMissing,
				fmt.Sprintf("跨仓引用 %s 签名不一致：%s", ref.ID, ref.Note))
		}
	}
	sort.Slice(record.CrossRefs, func(i, j int) bool {
		return record.CrossRefs[i].ReferenceID < record.CrossRefs[j].ReferenceID
	})
}

func (s *Service) hasFreshFragment(repoID, symbol string) bool {
	for _, frag := range s.state.Fragments {
		if frag.RepoID == repoID && strings.EqualFold(frag.Symbol, symbol) &&
			(frag.Status == domain.CacheFresh || frag.Status == domain.CacheStale) {
			return true
		}
	}
	return false
}

// buildCoverage fills the item-by-item coverage block that explains what
// the response does and does not cover.
func (s *Service) buildCoverage(record *domain.QueryRecord, q domain.Question,
	langFound, servicesFound map[string]bool) {

	total := 0
	matchedSet := map[string]bool{}
	for _, repo := range s.state.Repositories {
		if q.ServiceHint == "" || strings.EqualFold(repo.Service, q.ServiceHint) {
			total++
			if servicesFound[repo.Service] {
				matchedSet[repo.Service] = true
			}
		}
	}
	asked := []string{}
	if q.Language != "" {
		asked = append(asked, q.Language)
	}
	found := sortedStrings(langFound)
	if q.Language != "" && !containsFold(found, q.Language) &&
		len(record.Evidence) == 0 {
		s.openGap(record, q, GapLanguageMissing,
			fmt.Sprintf("服务 %s 在语言 %s 下没有可核对实现", q.ServiceHint, q.Language))
	}
	record.Coverage = domain.Coverage{
		TotalServices:   total,
		MatchedServices: sortedStrings(matchedSet),
		LanguagesAsked:  asked,
		LanguagesFound:  found,
		EvidenceCount:   len(record.Evidence),
		CrossRepoCount:  len(record.CrossRefs),
		GapCount:        len(record.Gaps),
		FullyCovered:    len(record.Gaps) == 0 && len(record.Evidence) > 0,
		Summary: coverageSummary(record.Service, total,
			len(record.Evidence), len(record.CrossRefs), len(record.Gaps)),
	}
}

func coverageSummary(service string, total, evidence, crossRefs, gaps int) string {
	return fmt.Sprintf(
		"服务=%s：候选服务数=%d，命中证据=%d 条，跨仓引用=%d 条，未解决缺口=%d 个，完全覆盖=%t",
		service, total, evidence, crossRefs, gaps, gaps == 0 && evidence > 0)
}

// openGap registers an unresolved gap. Gaps are retained, never guessed.
func (s *Service) openGap(record *domain.QueryRecord, q domain.Question, reason, detail string) {
	gap := domain.Gap{
		ID:         nextID(&s.state.GapSeq, "gap"),
		QuestionID: q.ID, Service: q.ServiceHint, Language: q.Language,
		Symbol: q.Symbol, Reason: reason + ": " + detail,
		Status: domain.GapOpen, OpenedAt: s.clock.Now(),
	}
	s.state.Gaps[gap.ID] = &gap
	record.Gaps = append(record.Gaps, gap)
}
