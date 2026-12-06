package service

import (
	"encoding/json"
	"sort"
	"time"

	"changenotes/internal/domain"
	"changenotes/internal/store"
)

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// cloneJSON returns a deep copy via JSON round-trip so query results can be
// used after the store lock is released without racing mutations.
func cloneJSON[T any](in T) T {
	var out T
	data, err := json.Marshal(in)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(data, &out)
	return out
}

func clonePtr[T any](in *T) *T {
	if in == nil {
		return nil
	}
	out := cloneJSON(*in)
	return &out
}

func findRelease(state *store.State, version string) *domain.Release {
	for _, r := range state.Releases {
		if r.Version == version {
			return r
		}
	}
	return nil
}

func paragraphsOf(state *store.State, version string) []*domain.Paragraph {
	out := make([]*domain.Paragraph, 0)
	for _, p := range state.Paragraphs {
		if p.ReleaseVersion == version {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func findParagraph(state *store.State, version, id string) *domain.Paragraph {
	for _, p := range state.Paragraphs {
		if p.ReleaseVersion == version && p.ID == id {
			return p
		}
	}
	return nil
}

func findRollback(state *store.State, id string) *domain.Rollback {
	for _, rb := range state.Rollbacks {
		if rb.ID == id {
			return rb
		}
	}
	return nil
}

func findIncident(state *store.State, id string) *domain.Incident {
	for _, in := range state.Incidents {
		if in.ID == id {
			return in
		}
	}
	return nil
}

func addAuditLocked(state *store.State, st *store.Store, action, version, target, detail, actor, at string) *domain.AuditEvent {
	ev := &domain.AuditEvent{
		ID:             st.NextIDLocked("EV"),
		At:             at,
		Actor:          actor,
		Action:         action,
		ReleaseVersion: version,
		Target:         target,
		Detail:         detail,
	}
	state.Events = append(state.Events, ev)
	return ev
}

func refKey(ref domain.SourceRef) string { return ref.Kind + ":" + ref.ID }

func hasRef(p *domain.Paragraph, kind, id string) bool {
	for _, ref := range p.SourceRefs {
		if ref.Kind == kind && ref.ID == id {
			return true
		}
	}
	return false
}

// ReleaseView is the read model for a release and its ordered paragraphs.
type ReleaseView struct {
	*domain.Release
	Paragraphs     []*domain.Paragraph `json:"paragraphs"`
	ParagraphCount int                 `json:"paragraph_count"`
	StateCounts    map[string]int      `json:"state_counts"`
}

func buildReleaseViewLocked(state *store.State, version string) (*ReleaseView, error) {
	rel := findRelease(state, version)
	if rel == nil {
		return nil, domain.NotFound("发布版本不存在: " + version)
	}
	ps := paragraphsOf(state, version)
	cloned := make([]*domain.Paragraph, 0, len(ps))
	counts := map[string]int{}
	for _, p := range ps {
		cp := clonePtr(p)
		cloned = append(cloned, cp)
		counts[p.State]++
	}
	relCopy := clonePtr(rel)
	return &ReleaseView{
		Release:        relCopy,
		Paragraphs:     cloned,
		ParagraphCount: len(cloned),
		StateCounts:    counts,
	}, nil
}
