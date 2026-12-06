// Package store persists boards as permission-protected JSON files.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"whiteboardgraph/internal/models"
)

var (
	ErrNotFound   = errors.New("board not found")
	ErrForbidden  = errors.New("role not allowed to perform this action")
	ErrBadRequest = errors.New("invalid request")
)

// Actor is the authenticated caller identity derived from request headers.
type Actor struct {
	Name string
	Role Role
}

// Store is a directory-backed repository. Each board is one JSON document
// written with 0600 permissions so archives are not world-readable.
type Store struct {
	dir string
	mu  sync.Mutex
}

// New opens (and if needed creates) the data directory.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) path(id string) string {
	return filepath.Join(s.dir, id+".json")
}

// List returns board summaries ordered by creation time.
func (s *Store) List() ([]*models.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var out []*models.Board
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := s.loadLocked(strings.TrimSuffix(e.Name(), ".json"))
		if err != nil {
			continue
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

// Get loads one board.
func (s *Store) Get(id string) (*models.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked(id)
}

func (s *Store) loadLocked(id string) (*models.Board, error) {
	data, err := os.ReadFile(s.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var b models.Board
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("corrupt board %s: %w", id, err)
	}
	return &b, nil
}

// Create makes a new empty board.
func (s *Store) Create(actor Actor, name string) (*models.Board, error) {
	if err := s.check(actor, ActionCreateBoard); err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("%w: board name is required", ErrBadRequest)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	b := &models.Board{
		ID:        newID("brd"),
		Name:      name,
		CreatedAt: now,
		UpdatedAt: now,
		Nodes:     []*models.Node{},
		Edges:     []*models.Edge{},
		Runs:      []models.Run{},
		Warnings:  []models.Warning{},
		Audit: []models.AuditEntry{{
			At: now, Actor: actor.Name, Role: string(actor.Role),
			Action: string(ActionCreateBoard), Target: name,
		}},
	}
	if err := s.writeLocked(b); err != nil {
		return nil, err
	}
	return b, nil
}

// Delete removes a board document.
func (s *Store) Delete(actor Actor, id string) error {
	if err := s.check(actor, ActionDeleteBoard); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.loadLocked(id); err != nil {
		return err
	}
	return os.Remove(s.path(id))
}

// Update applies a mutation with the lock held and appends an audit record.
func (s *Store) Update(actor Actor, id string, mutate func(*models.Board) (action Action, target string, err error)) (*models.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := s.loadLocked(id)
	if err != nil {
		return nil, err
	}
	beforeSummary := summarize(b, "")
	action, target, err := mutate(b)
	if err != nil {
		return nil, err
	}
	if err := s.check(actor, action); err != nil {
		return nil, err
	}
	b.UpdatedAt = time.Now().UTC()
	b.Audit = append(b.Audit, models.AuditEntry{
		At:     b.UpdatedAt,
		Actor:  actor.Name,
		Role:   string(actor.Role),
		Action: string(action),
		Target: target,
		RunID:  latestRun(b),
		Before: beforeSummary,
		After:  summarize(b, target),
	})
	if err := s.writeLocked(b); err != nil {
		return nil, err
	}
	return b, nil
}

// summarize keeps the audit ledger compact: instead of archiving the whole
// board twice per entry, it stores only counts, statuses and positions.
func summarize(b *models.Board, target string) map[string]any {
	nodes := make([]map[string]any, 0, len(b.Nodes))
	for _, n := range b.Nodes {
		nodes = append(nodes, map[string]any{
			"id": n.ID, "label": n.Label, "status": n.Status,
			"position": n.Position, "stale": n.Stale,
		})
	}
	edges := make([]map[string]any, 0, len(b.Edges))
	for _, e := range b.Edges {
		edges = append(edges, map[string]any{
			"id": e.ID, "status": e.Status,
			"from": e.From.NodeID, "to": e.To.NodeID,
			"undeterminable": e.Undeterminable, "stale": e.Stale,
		})
	}
	return map[string]any{
		"target":     target,
		"runCounter": b.RunCounter,
		"nodes":      nodes,
		"edges":      edges,
		"warnings":   b.Warnings,
	}
}

func (s *Store) check(actor Actor, action Action) error {
	if !Allowed(actor.Role, action) {
		return fmt.Errorf("%w: %s cannot %s", ErrForbidden, actor.Role, action)
	}
	return nil
}

func (s *Store) writeLocked(b *models.Board) error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(b.ID) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(b.ID))
}

func latestRun(b *models.Board) string {
	if len(b.Runs) == 0 {
		return ""
	}
	return b.Runs[len(b.Runs)-1].ID
}

func newID(prefix string) string {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return prefix + "-" + hex.EncodeToString(buf[:])
}
