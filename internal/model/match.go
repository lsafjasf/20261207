package model

// MatchKind distinguishes real content correspondence from loose lexical
// proximity. Similar matches are always reported separately and must never be
// promoted into associations or treated as genuine content matches.
type MatchKind string

const (
	// MatchExact means the query term and evidence term share the same
	// normalized form, which establishes content correspondence.
	MatchExact MatchKind = "exact"
	// MatchSimilar means the terms are merely near-spelling; this never
	// counts as content correspondence.
	MatchSimilar MatchKind = "similar"
)

// SimilarThreshold is the maximum edit distance allowed for a similar match.
const SimilarThreshold = 2

// ClassifyMatch decides whether a candidate evidence term corresponds to the
// query term. Exact normalized equality is required for content
// correspondence; a small edit distance is otherwise flagged as similar only.
func ClassifyMatch(query, candidate string) (MatchKind, bool) {
	q := NormalizedTerm(query)
	c := NormalizedTerm(candidate)
	if q == "" || c == "" {
		return "", false
	}
	if q == c {
		return MatchExact, true
	}
	distance := levenshtein(q, c)
	if distance > 0 && distance <= SimilarThreshold {
		return MatchSimilar, true
	}
	return "", false
}

// Distance exposes the edit distance used when flagging similar matches.
func Distance(a, b string) int {
	return levenshtein(NormalizedTerm(a), NormalizedTerm(b))
}

// levenshtein computes the classic edit distance with O(n) space.
func levenshtein(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}

	prev := make([]int, len(rb)+1)
	next := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}

	for i := 1; i <= len(ra); i++ {
		next[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			next[j] = minInt(
				prev[j]+1,
				next[j-1]+1,
				prev[j-1]+cost,
			)
		}
		prev, next = next, prev
	}
	return prev[len(rb)]
}

func minInt(values ...int) int {
	lowest := values[0]
	for _, v := range values[1:] {
		if v < lowest {
			lowest = v
		}
	}
	return lowest
}
