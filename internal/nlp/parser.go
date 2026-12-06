package nlp

import (
	"sort"
	"strings"

	"nlqsql/internal/model"
)

// ConfidenceThreshold: any mapped mention below this score forces a
// clarification round instead of auto-generating SQL.
const ConfidenceThreshold = 0.75

// Parser maps natural-language Chinese questions to governed intents.
type Parser struct {
	catalog *model.Catalog
}

func New(c *model.Catalog) *Parser { return &Parser{catalog: c} }

// Parse extracts an intent. Ambiguous tokens are retained in Mentions so the
// caller can ask follow-up questions rather than silently guessing.
func (p *Parser) Parse(question string) *model.Intent {
	q := strings.TrimSpace(question)
	intent := &model.Intent{
		RawQuestion: q,
		Grain:       model.GrainTotal,
		Mentions:    []model.Mention{},
	}

	table, tableMention := p.matchTable(q)
	if table != nil {
		intent.Table = table.Name
		intent.Mentions = append(intent.Mentions, tableMention)
		intent.MinScore = tableMention.Score
	}

	tr, grain := parseTime(q)
	intent.TimeRange = tr
	intent.Grain = grain

	if table != nil {
		p.collectFields(q, table, intent)
	}

	intent.Filters = parseFilters(q)
	sort.SliceStable(intent.Mentions, func(i, j int) bool {
		return intent.Mentions[i].Score < intent.Mentions[j].Score
	})
	return intent
}

func (p *Parser) matchTable(q string) (*model.Table, model.Mention) {
	var best *model.Table
	bestMention := model.Mention{Text: q, Score: 0, MatchedOn: "none"}
	for _, t := range p.catalog.Tables {
		names := append([]string{t.Name}, t.Aliases...)
		for _, name := range names {
			switch {
			case strings.Contains(q, name):
				score := 0.95
				if name == t.Name {
					score = 1.0
				}
				if score > bestMention.Score {
					best = t
					bestMention = model.Mention{
						Text: name, Table: t.Name, Score: score,
						MatchedOn: "exact_alias",
					}
				}
			}
		}
	}
	return best, bestMention
}

func (p *Parser) collectFields(q string, t *model.Table, intent *model.Intent) {
	seen := map[string]bool{}
	for _, f := range t.Fields {
		score, matchedOn, hitText, ok := scoreField(q, f)
		if !ok {
			continue
		}
		mention := model.Mention{
			Text: hitText, FieldName: f.Name, Table: t.Name,
			Score: score, MatchedOn: matchedOn,
		}
		intent.Mentions = append(intent.Mentions, mention)
		if score < intent.MinScore {
			intent.MinScore = score
		}
		if seen[f.Name] {
			continue
		}
		seen[f.Name] = true
		if f.Kind == model.KindMeasure {
			intent.Measures = append(intent.Measures, f.Name)
		} else if f.Name != t.TimeCol {
			intent.Dimensions = append(intent.Dimensions, f.Name)
		}
	}

	// Default business measure when the question asks for volume/money
	// without naming a governed field.
	if len(intent.Measures) == 0 && containsAny(q, "多少", "数量", "规模", "汇总") {
		f := t.Field("order_count")
		if f != nil {
			intent.Measures = append(intent.Measures, "order_count")
			intent.Mentions = append(intent.Mentions, model.Mention{
				Text: "默认指标", FieldName: f.Name, Table: t.Name,
				Score: 0.6, MatchedOn: "default_measure",
			})
			intent.MinScore = minScore(intent.MinScore, 0.6)
		}
	}
}

func scoreField(q string, f *model.Field) (float64, string, string, bool) {
	if strings.Contains(q, f.Name) {
		return 1.0, "exact_name", f.Name, true
	}
	var best float64
	var bestAlias string
	for _, alias := range f.Aliases {
		if strings.Contains(q, alias) && 0.95 > best {
			best, bestAlias = 0.95, alias
		}
	}
	if best > 0 {
		return best, "exact_alias", bestAlias, true
	}
	return 0, "none", "", false
}

func parseFilters(q string) []string {
	var filters []string
	regionMarkers := []string{"华东", "华南", "华北", "华中", "西南", "西北", "东北"}
	for _, r := range regionMarkers {
		if strings.Contains(q, r) {
			filters = append(filters, "region="+r)
		}
	}
	if strings.Contains(q, "线上") {
		filters = append(filters, "channel=线上")
	}
	if strings.Contains(q, "线下") {
		filters = append(filters, "channel=线下")
	}
	return filters
}

func containsAny(q string, subs ...string) bool {
	for _, s := range subs {
		if strings.Contains(q, s) {
			return true
		}
	}
	return false
}

func minScore(current, candidate float64) float64 {
	if current == 0 || candidate < current {
		return candidate
	}
	return current
}
