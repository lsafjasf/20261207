package prefservice

import (
	"fmt"
	"slices"
	"time"
)

// isPersistent reports whether a preference belongs to long-term storage.
func isPersistent(p *Preference) bool {
	return p.Source != SourceSession
}

// sourceRank gives smaller numbers a higher precedence.
func sourceRank(s Source) int {
	switch s {
	case SourceExplicit:
		return 0
	case SourceRecent:
		return 1
	default:
		return 2
	}
}

// less defines the total ordering used when ranking candidates.
func less(a, b *Preference) bool {
	ap, bp := isPersistent(a), isPersistent(b)
	if ap != bp {
		return ap // long-term records always beat session records
	}
	if ar, br := sourceRank(a.Source), sourceRank(b.Source); ar != br {
		return ar < br
	}
	if ar, br := scopeRank[a.Scope], scopeRank[b.Scope]; ar != br {
		return ar < br
	}
	if !a.UpdatedAt.Equal(b.UpdatedAt) {
		return a.UpdatedAt.After(b.UpdatedAt) // most recent wins
	}
	return a.ID < b.ID // deterministic tie break
}

// Rank returns a copy of candidates ordered from strongest to weakest.
func Rank(candidates []*Preference) []*Preference {
	ranked := append([]*Preference(nil), candidates...)
	slices.SortStableFunc(ranked, func(a, b *Preference) int {
		if less(a, b) {
			return -1
		}
		if less(b, a) {
			return 1
		}
		return 0
	})
	return ranked
}

// ConflictReason explains why winner outranks loser.
func ConflictReason(winner, loser *Preference) string {
	switch {
	case isPersistent(winner) && !isPersistent(loser):
		return "long-term preference is not overridable by session selection"
	case sourceRank(winner.Source) < sourceRank(loser.Source):
		return "explicit setting outranks recent usage"
	case scopeRank[winner.Scope] < scopeRank[loser.Scope]:
		return "narrower scope is more applicable"
	default:
		return "more recently updated record wins"
	}
}

// Resolve ranks every candidate of a single kind and returns the
// resolution. When values disagree, every losing distinct value is a
// conflict against the winning record.
func Resolve(kind Kind, candidates []*Preference, now time.Time) Resolution {
	ranked := Rank(candidates)
	res := Resolution{Kind: kind, Candidates: ranked}
	if len(ranked) == 0 {
		return res
	}
	winner := ranked[0]
	res.Selected = winner
	return res
}

// CollectConflicts walks ranked candidates and reports every record
// whose value differs from the selected value.
func CollectConflicts(kind Kind, ranked []*Preference, run, version int64, now time.Time) []Conflict {
	if len(ranked) < 2 {
		return nil
	}
	winner := ranked[0]
	var conflicts []Conflict
	for index, candidate := range ranked[1:] {
		if candidate.Value == winner.Value {
			continue
		}
		winnerID, loserID := winner.ID, candidate.ID
		if winnerID == "" {
			winnerID = "winner"
		}
		if loserID == "" {
			loserID = fmt.Sprintf("loser-%d", index)
		}
		conflicts = append(conflicts, Conflict{
			ID:        winnerID + "-vs-" + loserID,
			UserID:    winner.UserID,
			Kind:      kind,
			Winner:    winner,
			Loser:     candidate,
			Reason:    ConflictReason(winner, candidate),
			Run:       run,
			Version:   version,
			CreatedAt: now,
		})
	}
	return conflicts
}
