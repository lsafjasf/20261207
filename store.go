package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	errLeaseNotFound = errors.New("lease: not found")
	errLeaseExpired  = errors.New("lease: expired")
	errLeaseResource = errors.New("lease: resource mismatch")
	errSessionNotFnd = errors.New("session: not found")
	errCellNotFound  = errors.New("cell: not found")
)

func newID(prefix string, n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + hex.EncodeToString(b)
}

// Store keeps sessions and leases in memory and persists every
// mutation as JSON files under dir.
type Store struct {
	dir      string
	mu       sync.Mutex
	sessions map[string]*Session
	leases   map[string]*Lease
}

func NewStore(dir string) (*Store, error) {
	for _, sub := range []string{"sessions", "evidence"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{
		dir:      dir,
		sessions: map[string]*Session{},
		leases:   map[string]*Lease{},
	}, nil
}

func (st *Store) AddSession(s *Session) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.sessions[s.ID] = s
}

func (st *Store) Session(id string) (*Session, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.sessions[id]
	if !ok {
		return nil, errSessionNotFnd
	}
	return s, nil
}

// SaveSession writes the recognized values plus evidence tiles of the
// session to data/sessions/<id>.json and the mock ground truth to a
// private sidecar file.
func (st *Store) SaveSession(s *Session) error {
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(st.dir, "sessions", s.ID+".json"), body, 0o644); err != nil {
		return err
	}
	truth, err := json.Marshal(map[string]any{"id": s.ID, "truth": s.truth})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(st.dir, "sessions", s.ID+".mock.json"), truth, 0o644)
}

// GrantLease creates a lease on resource for owner.
func (st *Store) GrantLease(resource, owner string, ttlMs int64) (*Lease, error) {
	if ttlMs <= 0 {
		ttlMs = 120000
	}
	if ttlMs > 600000 {
		ttlMs = 600000
	}
	now := time.Now()
	l := &Lease{
		Token:     newID("", 12),
		Resource:  resource,
		Owner:     owner,
		GrantedAt: now,
		ExpiresAt: now.Add(time.Duration(ttlMs) * time.Millisecond),
		TTLMs:     ttlMs,
	}
	st.mu.Lock()
	st.leases[l.Token] = l
	st.mu.Unlock()
	return l, st.saveLeases()
}

// CheckLease validates a lease token for resource.
func (st *Store) CheckLease(token, resource string) error {
	st.mu.Lock()
	l, ok := st.leases[token]
	st.mu.Unlock()
	if !ok {
		return errLeaseNotFound
	}
	return l.Valid(resource, time.Now())
}

func (st *Store) saveLeases() error {
	st.mu.Lock()
	list := make([]*Lease, 0, len(st.leases))
	for _, l := range st.leases {
		list = append(list, l)
	}
	st.mu.Unlock()
	body, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(st.dir, "leases.json"), body, 0o644)
}

// EvidencePath returns the repo-relative artifact path for a cell tile.
func EvidencePath(runID string, row, col int) string {
	return fmt.Sprintf("evidence/%s_r%dc%d.png", runID, row, col)
}

// WriteEvidencePNG stores one evidence tile under data/evidence.
func (st *Store) WriteEvidencePNG(relPath string, png []byte) error {
	return os.WriteFile(filepath.Join(st.dir, relPath), png, 0o644)
}
