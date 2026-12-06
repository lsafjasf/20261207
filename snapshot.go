package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// QuerySnapshot is an immutable, content-addressed lock of a query result.
// The server — never the model — owns the locked title, unit, legend and
// time window, so every later comparison has a trustworthy baseline.
type QuerySnapshot struct {
	ID         string            `json:"id"`
	QueryID    string            `json:"queryId"`
	Version    int               `json:"version"`
	Scenario   string            `json:"scenario,omitempty"`
	Query      QueryPayload      `json:"query"`
	QueryHash  string            `json:"queryHash"`
	LockedAt   time.Time         `json:"lockedAt"`
	Source     string            `json:"source"` // api | mock
	ItemHashes map[string]string `json:"itemHashes"`
}

// digest deterministically hashes any JSON-serializable value.
func digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// shortHash returns a 12-char content id.
func shortHash(v any) string {
	return digest(v)[:12]
}

// payloadHashes computes one fingerprint per chart dimension plus a whole
// payload hash. Item-level hashes are what let a refresh invalidate only the
// annotations tied to changed dimensions.
func payloadHashes(q QueryPayload) map[string]string {
	legendKeys := make([]string, 0, len(q.Series))
	legendLabels := make(map[string]string, len(q.Series))
	for _, s := range q.Series {
		legendKeys = append(legendKeys, s.Key)
		legendLabels[s.Key] = s.Label
	}
	return map[string]string{
		ItemTitle:      digest(q.Title),
		ItemUnit:       digest(q.Unit),
		ItemLegend:     digest(map[string]any{"keys": legendKeys, "labels": legendLabels}),
		ItemTimeWindow: digest(q.TimeWindow),
		"payload":      digest(q),
	}
}

// sameTimeWindow compares two time windows on the UTC instant.
func sameTimeWindow(a, b TimeWindow) bool {
	return a.Start.UTC().Equal(b.Start.UTC()) && a.End.UTC().Equal(b.End.UTC())
}

// lockRequest is the body for POST /api/snapshots/lock.
type lockRequest struct {
	QueryID  string       `json:"queryId"`
	Scenario string       `json:"scenario,omitempty"`
	Source   string       `json:"source,omitempty"`
	Query    QueryPayload `json:"query"`
}

// validatePayload rejects queries that cannot anchor a faithful chart.
func validatePayload(q QueryPayload) error {
	if q.Title == "" {
		return fmt.Errorf("query title is required")
	}
	if q.TimeWindow.End.Before(q.TimeWindow.Start) {
		return fmt.Errorf("timeWindow end must not be before start")
	}
	seen := map[string]bool{}
	for _, s := range q.Series {
		if s.Key == "" {
			return fmt.Errorf("series key is required")
		}
		if seen[s.Key] {
			return fmt.Errorf("duplicate series key %q", s.Key)
		}
		seen[s.Key] = true
	}
	return nil
}

// lockSnapshot freezes a query result into an immutable snapshot. If the exact
// payload was already locked for the same query id, the existing snapshot is
// returned (content de-duplication).
func (s *Store) lockSnapshot(req lockRequest, now time.Time) (*QuerySnapshot, bool, error) {
	if req.QueryID == "" {
		return nil, false, fmt.Errorf("queryId is required")
	}
	if err := validatePayload(req.Query); err != nil {
		return nil, false, err
	}
	source := req.Source
	if source == "" {
		source = "api"
	}
	payloadHash := digest(req.Query)
	for _, snap := range s.state.Snapshots {
		if snap.QueryID == req.QueryID && snap.QueryHash == payloadHash {
			return snap, true, nil
		}
	}
	version := 1
	for _, snap := range s.state.Snapshots {
		if snap.QueryID == req.QueryID && snap.Version >= version {
			version = snap.Version + 1
		}
	}
	snap := &QuerySnapshot{
		ID:         fmt.Sprintf("snap-%d-%s", s.nextSeq("snap"), shortHash(payloadHash)),
		QueryID:    req.QueryID,
		Version:    version,
		Scenario:   req.Scenario,
		Query:      req.Query,
		QueryHash:  payloadHash,
		LockedAt:   now.UTC(),
		Source:     source,
		ItemHashes: payloadHashes(req.Query),
	}
	s.state.Snapshots = append(s.state.Snapshots, snap)
	return snap, false, nil
}
