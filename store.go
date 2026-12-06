package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store persists query snapshots, stale files and receipts as JSON files.
type Store struct {
	dir   string
	mu    sync.Mutex
	seq   int
	runID string
}

func NewStore(dir, runID string) (*Store, error) {
	for _, sub := range []string{"snapshots", "stale", "receipts", "submissions"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{dir: dir, runID: runID}, nil
}

func (s *Store) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%s-%06d", prefix, s.runID, s.seq)
}

func (s *Store) writeJSON(sub, id string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, sub, id+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SaveSnapshot persists a query snapshot and its receipt.
func (s *Store) SaveSnapshot(query, lang string, hits []SearchHit) (QuerySnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := QuerySnapshot{
		ID: s.nextID("snap"), Query: query, Lang: lang,
		Hits: hits, RunID: s.runID, CreatedAt: time.Now().UTC(),
	}
	if err := s.writeJSON("snapshots", snap.ID, snap); err != nil {
		return snap, err
	}
	err := s.saveReceiptLocked("search", fmt.Sprintf("query=%q lang=%q hits=%d", query, lang, len(hits)))
	return snap, err
}

// SaveStale persists a stale-file record and its receipt.
func (s *Store) SaveStale(stale *StaleFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stale.OfflineAt = time.Now().UTC()
	if err := s.writeJSON("stale", s.nextID("stale"), stale); err != nil {
		return err
	}
	return s.saveReceiptLocked("update",
		fmt.Sprintf("path=%s old=%s new=%s", stale.Path, stale.OldDigest, stale.NewDigest))
}

// SaveReceipt persists a standalone receipt (rename, submission, ...).
func (s *Store) SaveReceipt(op, detail string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveReceiptLocked(op, detail)
}

func (s *Store) saveReceiptLocked(op, detail string) error {
	r := Receipt{
		ID: s.nextID("rcpt"), Op: op, Detail: detail,
		RunID: s.runID, CreatedAt: time.Now().UTC(),
	}
	return s.writeJSON("receipts", r.ID, r)
}

// SaveSubmission persists the current state of a staged submission.
func (s *Store) SaveSubmission(sub *Submission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeJSON("submissions", sub.ID, sub)
}
