package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/policy"
)

type Store struct {
	mu           sync.RWMutex
	dir          string
	casesPath    string
	policiesPath string
	receiptsPath string
	originalsDir string
	safeDir      string

	cases      map[string]*domain.Case
	policyFile policyFile
	receipts   []domain.Receipt
}

type policyFile struct {
	ActiveVersion string          `json:"active_version"`
	Policies      []policy.Policy `json:"policies"`
	Events        []policy.Event  `json:"events,omitempty"`
}

func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, fmt.Errorf("data directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	st := &Store{
		dir:          dir,
		casesPath:    filepath.Join(dir, "cases.json"),
		policiesPath: filepath.Join(dir, "policies.json"),
		receiptsPath: filepath.Join(dir, "receipts.json"),
		originalsDir: filepath.Join(dir, "originals"),
		safeDir:      filepath.Join(dir, "safe"),
		cases:        make(map[string]*domain.Case),
		receipts:     []domain.Receipt{},
	}
	for _, directory := range []string{st.originalsDir, st.safeDir} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return nil, err
		}
	}
	if err := st.loadCases(); err != nil {
		return nil, err
	}
	if err := st.loadPolicies(); err != nil {
		return nil, err
	}
	if err := st.loadReceipts(); err != nil {
		return nil, err
	}
	if len(st.policyFile.Policies) == 0 {
		st.policyFile.Policies = policy.DefaultPolicies()
		st.policyFile.ActiveVersion = st.policyFile.Policies[len(st.policyFile.Policies)-1].Version
		if err := st.writePoliciesLocked(); err != nil {
			return nil, err
		}
	}
	return st, nil
}

func (s *Store) loadCases() error {
	data, err := os.ReadFile(s.casesPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var cases []*domain.Case
	if err := json.Unmarshal(data, &cases); err != nil {
		return fmt.Errorf("parse %s: %w", s.casesPath, err)
	}
	for _, item := range cases {
		if item != nil {
			s.cases[item.ID] = item
		}
	}
	return nil
}

func (s *Store) loadReceipts() error {
	data, err := os.ReadFile(s.receiptsPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, &s.receipts)
}

func (s *Store) SaveCase(item *domain.Case) error {
	if item == nil || item.ID == "" {
		return fmt.Errorf("cannot save case without id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cases[item.ID] = item
	return s.writeCasesLocked()
}

func (s *Store) GetCase(id string) (*domain.Case, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.cases[id]
	if !ok {
		return nil, fmt.Errorf("%w: case %q", domain.ErrNotFound, id)
	}
	return cloneCase(item), nil
}

func (s *Store) ListCases() []*domain.Case {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.cases))
	for id := range s.cases {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]*domain.Case, 0, len(ids))
	for _, id := range ids {
		items = append(items, cloneCase(s.cases[id]))
	}
	return items
}

func (s *Store) writeCasesLocked() error {
	ids := make([]string, 0, len(s.cases))
	for id := range s.cases {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]*domain.Case, 0, len(ids))
	for _, id := range ids {
		items = append(items, s.cases[id])
	}
	return WriteJSONAtomic(s.casesPath, items)
}

func (s *Store) AppendReceipt(receipt domain.Receipt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.receipts = append(s.receipts, receipt)
	return WriteJSONAtomic(s.receiptsPath, s.receipts)
}

func (s *Store) ListReceipts() []domain.Receipt {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Receipt(nil), s.receipts...)
}

func WriteJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(directory, ".tmp-json-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(0o644); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
