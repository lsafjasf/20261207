// Package seed loads the deterministic local fixtures (releases, commits,
// incidents, rollbacks, human summaries and published snapshots) from the
// embedded testdata directory into the JSON store.
package seed

import (
	"encoding/json"
	"fmt"

	changenotes "changenotes"
	"changenotes/internal/domain"
	"changenotes/internal/store"
)

func loadList[T any](name string) ([]T, error) {
	data, err := changenotes.ReadTestData(name)
	if err != nil {
		return nil, fmt.Errorf("read embedded %s: %w", name, err)
	}
	var out []T
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	return out, nil
}

// Load replaces the seed-owned tables with the embedded fixtures and persists
// them. It is intended for a freshly opened store; runtime tables
// (paragraphs, withdrawals, deliveries, audit events) are untouched.
func Load(st *store.Store) error {
	releases, err := loadList[domain.Release]("testdata/seed/releases.json")
	if err != nil {
		return err
	}
	commits, err := loadList[domain.Commit]("testdata/seed/commits.json")
	if err != nil {
		return err
	}
	incidents, err := loadList[domain.Incident]("testdata/seed/incidents.json")
	if err != nil {
		return err
	}
	rollbacks, err := loadList[domain.Rollback]("testdata/seed/rollbacks.json")
	if err != nil {
		return err
	}
	summaries, err := loadList[domain.ManualSummary]("testdata/seed/manual_summaries.json")
	if err != nil {
		return err
	}
	snapshots, err := loadList[domain.PublishedSnapshot]("testdata/seed/published_snapshots.json")
	if err != nil {
		return err
	}

	st.Lock()
	defer st.Unlock()
	state := st.State()
	state.Releases = ptrSlice(releases)
	state.Commits = ptrSlice(commits)
	state.Incidents = ptrSlice(incidents)
	state.Rollbacks = ptrSlice(rollbacks)
	state.Summaries = ptrSlice(summaries)
	state.Snapshots = ptrSlice(snapshots)

	for _, table := range []string{
		store.TableReleases, store.TableCommits, store.TableIncidents,
		store.TableRollbacks, store.TableSummaries, store.TableSnapshots,
	} {
		if err := st.PersistLocked(table); err != nil {
			return fmt.Errorf("persist %s: %w", table, err)
		}
	}
	return nil
}

func ptrSlice[T any](in []T) []*T {
	out := make([]*T, len(in))
	for i := range in {
		v := in[i]
		out[i] = &v
	}
	return out
}
