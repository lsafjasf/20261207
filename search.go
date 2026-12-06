package main

import (
	"math"
	"sort"
	"strings"
)

var tokenSplit = strings.NewReplacer(
	"(", " ", ")", " ", "{", " ", "}", " ", ".", " ",
	",", " ", ";", " ", ":", " ", "_", " ", "/", " ",
	"\"", " ", "'", " ", "=", " ", "<", " ", ">", " ",
)

func tokenize(s string) map[string]int {
	out := map[string]int{}
	for _, tok := range strings.Fields(tokenSplit.Replace(strings.ToLower(s))) {
		if len(tok) > 1 {
			out[tok]++
		}
	}
	return out
}

// cosineSim scores term-frequency overlap between query and snippet.
func cosineSim(query, doc map[string]int) float64 {
	var dot, qn, dn float64
	for tok, qf := range query {
		qn += float64(qf * qf)
		if df, ok := doc[tok]; ok {
			dot += float64(qf * df)
		}
	}
	for _, df := range doc {
		dn += float64(df * df)
	}
	if qn == 0 || dn == 0 {
		return 0
	}
	return dot / (math.Sqrt(qn) * math.Sqrt(dn))
}

// Search ranks online snippets by symbol match, version and similarity.
func (ix *Index) Search(query, lang string, limit int) []SearchHit {
	if limit <= 0 {
		limit = 10
	}
	qtoks := tokenize(query)
	qlower := strings.ToLower(query)
	maxVersion := 1
	for _, v := range ix.versions {
		if v > maxVersion {
			maxVersion = v
		}
	}
	var hits []SearchHit
	for _, s := range ix.snippets {
		if s.Status != StatusOnline {
			continue
		}
		if lang != "" && s.Lang != lang {
			continue
		}
		exact := s.Symbol == query
		symbolHit := exact || strings.Contains(strings.ToLower(s.Symbol), qlower)
		sim := cosineSim(qtoks, tokenize(s.Symbol+" "+s.Content))
		if !symbolHit && sim == 0 {
			continue
		}
		score := sim
		if exact {
			score += 0.5 // exact-case symbol match outranks fuzzy ones
		}
		if symbolHit {
			score += 1.0 // symbol match dominates
		}
		score += 0.1 * float64(s.Version) / float64(maxVersion) // freshness
		hits = append(hits, SearchHit{Snippet: *s, Score: score, SymbolHit: symbolHit})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Snippet.ID < hits[j].Snippet.ID
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// Definition resolves a symbol ID to its current online definition snippet.
func (ix *Index) Definition(symbolID string) *Snippet {
	for _, id := range ix.bySymbol[symbolID] {
		if s := ix.snippets[id]; s.Status == StatusOnline {
			return s
		}
	}
	return nil
}

// Callers finds online snippets whose bodies reference the symbol name,
// excluding the definition itself. Works across languages and repos.
func (ix *Index) Callers(symbolID string) []Snippet {
	def := ix.Definition(symbolID)
	if def == nil {
		return nil
	}
	name := def.Symbol
	var out []Snippet
	for _, s := range ix.snippets {
		if s.Status != StatusOnline || s.ID == def.ID {
			continue
		}
		if strings.Contains(s.Content, name+"(") || strings.Contains(s.Content, name+" (") {
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
