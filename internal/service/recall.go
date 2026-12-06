package service

import (
	"sort"
	"strings"

	"memorytrace/internal/domain"
)

const minRecallScore = 10

type recallHit struct {
	memory   *domain.Memory
	source   *domain.Source
	score    int
	keywords []string
}

func matchQuestion(question string, mem *domain.Memory) (int, []string) {
	q := strings.ToLower(strings.TrimSpace(question))
	if q == "" {
		return 0, nil
	}
	seen := map[string]bool{}
	var matched []string
	score := 0
	for _, keyword := range mem.Keywords {
		k := strings.ToLower(strings.TrimSpace(keyword))
		if k == "" || seen[k] {
			continue
		}
		if strings.Contains(q, k) || (len([]rune(q)) >= 2 && strings.Contains(k, q)) {
			seen[k] = true
			matched = append(matched, keyword)
			score += 10
		}
	}
	sort.Strings(matched)
	return score, matched
}

func (s *Service) recallLocked(question string) ([]recallHit, []domain.RecallExclusion) {
	var hits []recallHit
	var excluded []domain.RecallExclusion
	for _, mem := range s.state.Memories {
		src := s.state.Source(mem.SourceID)
		if mem.Status == domain.MemoryRevoked {
			excluded = append(excluded, domain.RecallExclusion{
				MemoryID: mem.ID, SourceID: mem.SourceID, Reason: "memory_revoked",
			})
			continue
		}
		if src == nil {
			excluded = append(excluded, domain.RecallExclusion{
				MemoryID: mem.ID, SourceID: mem.SourceID, Reason: "source_missing",
			})
			continue
		}
		if src.Status == domain.SourceDeleted {
			excluded = append(excluded, domain.RecallExclusion{
				MemoryID: mem.ID, SourceID: mem.SourceID, Reason: "source_deleted",
			})
			continue
		}
		score, matched := matchQuestion(question, mem)
		if score < minRecallScore {
			continue
		}
		hits = append(hits, recallHit{memory: mem, source: src, score: score, keywords: matched})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].memory.ID < hits[j].memory.ID
	})
	sort.Slice(excluded, func(i, j int) bool { return excluded[i].MemoryID < excluded[j].MemoryID })
	return hits, excluded
}

func detectConflicts(hits []recallHit, conflictID func(int) string) []domain.Conflict {
	groups := map[string][]recallHit{}
	for _, hit := range hits {
		if hit.memory.ConflictGroup == "" {
			continue
		}
		groups[hit.memory.ConflictGroup] = append(groups[hit.memory.ConflictGroup], hit)
	}
	var out []domain.Conflict
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, group := range keys {
		candidates := groups[group]
		if len(candidates) < 2 || !distinctContent(candidates) {
			continue
		}
		ids := make([]string, 0, len(candidates))
		topic := candidates[0].memory.Topic
		for _, hit := range candidates {
			ids = append(ids, hit.memory.ID)
		}
		out = append(out, domain.Conflict{
			ID:        conflictID(len(out)),
			Group:     group,
			Topic:     topic,
			MemoryIDs: ids,
			Reason:    "同一主题的相似记忆内容冲突；候选全部保留，等待人工确认",
		})
	}
	return out
}

func distinctContent(hits []recallHit) bool {
	seen := map[string]bool{}
	for _, hit := range hits {
		content := strings.TrimSpace(hit.memory.Content)
		if seen[content] {
			continue
		}
		if len(seen) > 0 {
			return true
		}
		seen[content] = true
	}
	return false
}

// Recall is the explicit, auditable recall path. Revoked memories and
// memories whose source was deleted are returned as exclusions, never as hits.
func (s *Service) Recall(question string) domain.RecallResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	hits, excluded := s.recallLocked(question)
	result := domain.RecallResult{
		Question: question,
		Hits:     make([]domain.RecallHit, 0, len(hits)),
		Excluded: append([]domain.RecallExclusion{}, excluded...),
	}
	for _, hit := range hits {
		result.Hits = append(result.Hits, domain.RecallHit{
			Memory:   cloneMemory(hit.memory),
			Source:   cloneSource(hit.source),
			Score:    hit.score,
			Keywords: append([]string(nil), hit.keywords...),
			Conflict: hit.memory.ConflictGroup != "",
		})
	}
	conflicts := detectConflicts(hits, func(i int) string {
		if len(hits) == 1 {
			return "recall-conflict"
		}
		return "recall-conflict-" + itoa(i+1)
	})
	result.Conflicts = conflicts
	if result.Conflicts == nil {
		result.Conflicts = []domain.Conflict{}
	}
	return result
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
