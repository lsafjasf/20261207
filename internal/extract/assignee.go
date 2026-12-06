package extract

import (
	"sort"
	"strconv"
	"strings"

	"voicetask/internal/domain"
)

// matchAssignees 在联系人目录中匹配说话人提到的负责人，返回按置信度排序的候选。
// 低置信候选同样返回（带理由），由分步确认环节决定，绝不自动指派。
func (s *Service) matchAssignees(text string, uncertainTexts map[string]float64) []domain.AssigneeCandidate {
	type scored struct {
		c    domain.AssigneeCandidate
		conf float64
	}

	var hits []scored
	for _, contact := range s.contacts {
		names := append([]string{contact.Name}, contact.Aliases...)
		best := 0.0
		var matchedOn, reason string

		for _, name := range names {
			if name == "" {
				continue
			}
			conf, how := scoreName(text, name, uncertainTexts)
			if conf > best {
				best, matchedOn = conf, name
				reason = how
			}
		}

		if best >= ContactMatchFloor {
			reasons := []string{reason}
			if c, ok := uncertainTexts[matchedOn]; ok {
				reasons = append(reasons, "token-confidence="+strconv.FormatFloat(c, 'f', 2, 64))
				best = minFloat(best, c)
			}
			hits = append(hits, scored{
				conf: round2(best),
				c: domain.AssigneeCandidate{
					ContactID:  contact.ID,
					Name:       contact.Name,
					Confidence: round2(best),
					MatchedOn:  matchedOn,
					Reasons:    reasons,
				},
			})
		}
	}

	sort.SliceStable(hits, func(i, j int) bool { return hits[i].conf > hits[j].conf })
	out := make([]domain.AssigneeCandidate, 0, len(hits))
	for _, h := range hits {
		h.c.Confidence = h.conf
		out = append(out, h.c)
	}
	return out
}

func scoreName(text, name string, uncertain map[string]float64) (float64, string) {
	switch {
	case strings.Contains(text, name):
		base := 0.93
		if len([]rune(name)) == 1 {
			base = 0.72 // 单字名误匹配概率高
		}
		return base, "exact-substring"
	case strings.Contains(text, name+"负责") || strings.Contains(text, name+"跟进"):
		return 0.95, "role-pattern"
	default:
		// 近音备选词命中（口音/噪声导致）：给低分候选并说明来源。
		for tok, conf := range uncertain {
			for _, alt := range alternativesOf(tok) {
				if alt == name {
					return round2(minFloat(0.55, conf+0.1)), "phonetic-alternative"
				}
			}
		}
		return 0, ""
	}
}

// alternativesOf 复用转写层混淆表，避免循环依赖：仅暴露简单内置映射。
func alternativesOf(token string) []string {
	if table, ok := phoneticTable[token]; ok {
		return table
	}
	return nil
}

var phoneticTable = map[string][]string{
	"王": {"汪", "黄"}, "汪": {"王", "黄"}, "黄": {"王", "汪"},
	"李": {"黎", "吕"}, "黎": {"李", "吕"}, "张": {"章", "姜"},
	"章": {"张", "姜"}, "陈": {"程", "岑"}, "程": {"陈", "岑"},
	"刘": {"柳", "牛"}, "周": {"邹", "朱"},
}
