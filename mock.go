package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"time"
)

//go:embed mockdata/*.json
var mockFS embed.FS

// MockScenario is a local replay fixture: a query payload plus one or more
// AI candidate configs that intentionally contain conflicts.
type MockScenario struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	QueryID    string          `json:"queryId"`
	Query      QueryPayload    `json:"query"`
	Candidates []MockCandidate `json:"candidates"`
}

// MockCandidate is a replayable chart draft within a scenario.
type MockCandidate struct {
	Name   string      `json:"name"`
	Caller string      `json:"caller"`
	Config ChartConfig `json:"config"`
}

// mockSummary describes a scenario without its full payload.
type mockSummary struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	QueryID        string `json:"queryId"`
	CandidateCount int    `json:"candidateCount"`
}

// loadMockScenarios reads every bundled fixture.
func loadMockScenarios() ([]MockScenario, error) {
	entries, err := mockFS.ReadDir("mockdata")
	if err != nil {
		return nil, err
	}
	out := make([]MockScenario, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepathExt(entry.Name()) != ".json" {
			continue
		}
		b, err := mockFS.ReadFile("mockdata/" + entry.Name())
		if err != nil {
			return nil, err
		}
		var sc MockScenario
		if err := json.Unmarshal(b, &sc); err != nil {
			return nil, fmt.Errorf("parse %s: %w", entry.Name(), err)
		}
		out = append(out, sc)
	}
	return out, nil
}

func filepathExt(name string) string {
	for i := len(name) - 1; i >= 0 && name[i] != '/'; i-- {
		if name[i] == '.' {
			return name[i:]
		}
	}
	return ""
}

// replaySummary is returned after a scenario replay.
type replaySummary struct {
	Run          *ReplayRun        `json:"run"`
	SnapshotIDs  []string          `json:"snapshotIds"`
	CandidateIDs []string          `json:"candidateIds"`
	ConflictIDs  []string          `json:"conflictIds"`
	Snapshots    []*QuerySnapshot  `json:"snapshots"`
	Candidates   []*ChartCandidate `json:"candidates"`
	Conflicts    []*Conflict       `json:"conflicts"`
}

// replayScenario locks the scenario query (de-duplicated by content) and
// re-creates every candidate with fresh versioned conflicts. Nothing is
// deleted: prior snapshots, statuses and versions stay on record so the
// full dispute history remains inspectable.
func (s *Store) replayScenario(scenarioID, caller string, now time.Time) (*replaySummary, error) {
	scenarios, err := loadMockScenarios()
	if err != nil {
		return nil, err
	}
	var sc *MockScenario
	for i := range scenarios {
		if scenarios[i].ID == scenarioID {
			sc = &scenarios[i]
			break
		}
	}
	if sc == nil {
		return nil, fmt.Errorf("mock scenario %q not found", scenarioID)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	snap, _, err := s.lockSnapshot(lockRequest{
		QueryID:  sc.QueryID,
		Scenario: sc.ID,
		Source:   "mock",
		Query:    sc.Query,
	}, now)
	if err != nil {
		return nil, err
	}

	run := &ReplayRun{
		ID:           fmt.Sprintf("replay-%d", s.nextSeq("replay")),
		Scenario:     sc.ID,
		SnapshotIDs:  []string{snap.ID},
		CandidateIDs: []string{},
		ConflictIDs:  []string{},
		ReplayedAt:   now.UTC(),
	}

	summary := &replaySummary{
		Run:          run,
		SnapshotIDs:  []string{snap.ID},
		CandidateIDs: []string{},
		ConflictIDs:  []string{},
		Snapshots:    []*QuerySnapshot{snap},
		Candidates:   []*ChartCandidate{},
		Conflicts:    []*Conflict{},
	}

	for _, mc := range sc.Candidates {
		cand, _, err := s.createCandidate(snap, mc.Config, "mock-replay", nonEmpty(mc.Caller, caller), false, now)
		if err != nil {
			return nil, err
		}
		run.CandidateIDs = append(run.CandidateIDs, cand.ID)
		summary.CandidateIDs = append(summary.CandidateIDs, cand.ID)
		summary.Candidates = append(summary.Candidates, cand)
		for _, cid := range cand.ConflictIDs {
			run.ConflictIDs = append(run.ConflictIDs, cid)
			summary.ConflictIDs = append(summary.ConflictIDs, cid)
			if c := s.conflictByID(cid); c != nil {
				summary.Conflicts = append(summary.Conflicts, c)
			}
		}
	}

	s.state.Replays = append(s.state.Replays, run)
	if err := s.persist(); err != nil {
		return nil, err
	}
	return summary, nil
}
