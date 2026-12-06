package interest

import (
	"fmt"
	"hash/fnv"
	"math/rand"
)

// MockEvidenceSource builds fuzzy interest evidence entirely locally.
//
// The evidence is intentionally weak: signals are noisy behavioural hints
// and every confidence value stays below 0.6, so an inference can never be
// mistaken for an authorization. Output is deterministic for a given
// (userID, round) pair.
type MockEvidenceSource struct{}

var candidateTags = []string{
	"coffee", "hiking", "jazz", "photography", "cycling",
	"vegetarian", "board-games", "astronomy", "pottery", "running",
}

var fuzzySignals = []string{
	"dwell-time-spike",
	"scroll-pause-repeat",
	"cross-topic-click",
	"search-query-near-miss",
	"shared-link-hover",
}

func seededRand(userID string, round int) *rand.Rand {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s#%d", userID, round)
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

// Collect returns up to limit fuzzy evidence bundles. Round lets callers
// ask for a fresh observation batch without any network dependency.
func (MockEvidenceSource) Collect(userID string, round, limit int) []Evidence {
	if limit <= 0 {
		limit = 3
	}
	rng := seededRand(userID, round)
	if limit > len(candidateTags) {
		limit = len(candidateTags)
	}
	start := rng.Intn(len(candidateTags))
	out := make([]Evidence, 0, limit)
	for i := 0; i < limit; i++ {
		tag := candidateTags[(start+i)%len(candidateTags)]
		signal := fuzzySignals[rng.Intn(len(fuzzySignals))]
		// Fuzzy band: 0.28–0.58, never high enough to imply consent.
		confidence := 0.28 + rng.Float64()*0.30
		out = append(out, Evidence{
			Source:     "local-mock",
			Signal:     fmt.Sprintf("%s->%s", signal, tag),
			Confidence: roundTo2(confidence),
			ObservedAt: "round-" + fmt.Sprint(round),
		})
	}
	return out
}

func roundTo2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
