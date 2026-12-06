package licensing

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store is an in-memory repository; audit records are appended to a JSON file.
type Store struct {
	mu        sync.Mutex
	assets    map[string]*Asset
	derived   map[string]*DerivedContent
	changes   map[string]*ChangeRequest
	exports   []ExportRecord
	auditSeq  int
	auditPath string
}

func NewStore(auditPath string) *Store {
	return &Store{
		assets:    map[string]*Asset{},
		derived:   map[string]*DerivedContent{},
		changes:   map[string]*ChangeRequest{},
		auditPath: auditPath,
	}
}

var ErrNotFound = errors.New("not found")

func (s *Store) AddAsset(a *Asset) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.assets[a.ID] = a
}

func (s *Store) Asset(id string) (*Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.assets[id]
	if !ok {
		return nil, fmt.Errorf("asset %s: %w", id, ErrNotFound)
	}
	return a, nil
}

func (s *Store) Assets() []*Asset {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Asset, 0, len(s.assets))
	for _, a := range s.assets {
		out = append(out, a)
	}
	return out
}

func (s *Store) AddDerived(d *DerivedContent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.derived[d.ID] = d
}

func (s *Store) Derived(id string) (*DerivedContent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.derived[id]
	if !ok {
		return nil, fmt.Errorf("derived %s: %w", id, ErrNotFound)
	}
	return d, nil
}

// DerivedForAsset lists derived content produced from an asset.
func (s *Store) DerivedForAsset(assetID string) []*DerivedContent {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*DerivedContent
	for _, d := range s.derived {
		if d.AssetID == assetID {
			out = append(out, d)
		}
	}
	return out
}

func (s *Store) PutChange(c *ChangeRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changes[c.ID] = c
}

func (s *Store) Change(id string) (*ChangeRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.changes[id]
	if !ok {
		return nil, fmt.Errorf("change %s: %w", id, ErrNotFound)
	}
	return c, nil
}

func (s *Store) AddExport(e ExportRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.exports = append(s.exports, e)
}

func (s *Store) Exports() []ExportRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ExportRecord(nil), s.exports...)
}

// AppendAudit assigns a sequence number and delivers the record to the
// JSON audit file, retaining old values supplied by the caller.
func (s *Store) AppendAudit(rec AuditRecord) error {
	s.mu.Lock()
	s.auditSeq++
	rec.Seq = s.auditSeq
	if rec.At.IsZero() {
		rec.At = time.Now().UTC()
	}
	path := s.auditPath
	s.mu.Unlock()

	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return err
}
