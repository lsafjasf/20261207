package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"nlqsql/internal/model"
)

// Store is the in-memory governed catalog and query registry.
// All access is mutex-guarded so schema/permission changes are atomic
// relative to query generation and revalidation.
type Store struct {
	mu      sync.RWMutex
	catalog *model.Catalog
	queries map[string]*model.Query
	snaps   map[string]*model.Snapshot
}

func New(c *model.Catalog) *Store {
	return &Store{
		catalog: c,
		queries: make(map[string]*model.Query),
		snaps:   make(map[string]*model.Snapshot),
	}
}

func (s *Store) Catalog() *model.Catalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.catalog
}

// Hash returns a stable content hash of the governed catalog so callers can
// tell whether a stored query was validated against the current schema.
func (s *Store) Hash() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return hashCatalog(s.catalog)
}

func hashCatalog(c *model.Catalog) string {
	// Encode a normalized, alias-stable projection so map iteration order
	// never changes the hash.
	type fieldPO struct {
		Name, Column, Kind, DataType string
		Aliases                      []string
		MinGrain                     string
		Roles                        []string
		Version                      int
		Deprecated                   bool
	}
	type tablePO struct {
		Name    string
		TimeCol string
		Version int
		Fields  []fieldPO
	}
	tables := make([]tablePO, 0, len(c.Tables))
	for _, t := range c.Tables {
		po := tablePO{Name: t.Name, TimeCol: t.TimeCol, Version: t.Version}
		fields := make([]fieldPO, 0, len(t.Fields))
		for _, f := range t.Fields {
			roles := append([]string(nil), f.Roles...)
			sort.Strings(roles)
			aliases := append([]string(nil), f.Aliases...)
			sort.Strings(aliases)
			fields = append(fields, fieldPO{
				Name: f.Name, Column: f.Column, Kind: f.Kind,
				DataType: f.DataType, Aliases: aliases, MinGrain: f.MinGrain,
				Roles: roles, Version: f.Version, Deprecated: f.Deprecated,
			})
		}
		sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
		po.Fields = fields
		tables = append(tables, po)
	}
	sort.Slice(tables, func(i, j int) bool { return tables[i].Name < tables[j].Name })
	b, _ := json.Marshal(struct {
		Version string
		Tables  []tablePO
	}{c.SchemaVersion, tables})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

func (s *Store) SaveQuery(q *model.Query) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q.UpdatedAt = model.NowUTC()
	s.queries[q.ID] = q
}

func (s *Store) GetQuery(id string) (*model.Query, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q, ok := s.queries[id]
	return q, ok
}

func (s *Store) ListQueries() []*model.Query {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Query, 0, len(s.queries))
	for _, q := range s.queries {
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Store) SaveSnapshot(snap *model.Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snaps[snap.SnapshotID] = snap
}

func (s *Store) GetSnapshot(id string) (*model.Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap, ok := s.snaps[id]
	return snap, ok
}

// LatestSnapshot returns the most recently stored snapshot for a query.
func (s *Store) LatestSnapshot(queryID string) (*model.Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var latest *model.Snapshot
	for _, snap := range s.snaps {
		if snap.QueryID != queryID {
			continue
		}
		if latest == nil || snap.CreatedAt > latest.CreatedAt {
			latest = snap
		}
	}
	return latest, latest != nil
}

// MarkStale flips queries whose catalog hash no longer matches to stale.
func (s *Store) MarkStale() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.markStaleLocked()
}

func (s *Store) markStaleLocked() []string {
	h := hashCatalog(s.catalog)
	var affected []string
	for _, q := range s.queries {
		if q.CatalogHash != h && q.Status != model.StatusStale {
			q.Status = model.StatusStale
			q.Verification.Stale = true
			q.Verification.Valid = false
			q.UpdatedAt = model.NowUTC()
			affected = append(affected, q.ID)
		}
	}
	sort.Strings(affected)
	return affected
}

// BumpSchema increments the catalog version and deprecates a column,
// simulating a structural schema change that invalidates old queries.
func (s *Store) BumpSchema(deprecatedColumn string) (string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalog.SchemaVersion = bumpVersion(s.catalog.SchemaVersion)
	s.catalog.UpdatedAt = model.NowUTC()
	for _, t := range s.catalog.Tables {
		t.Version++
		for _, f := range t.Fields {
			f.Version++
			if f.Column == deprecatedColumn {
				f.Deprecated = true
			}
		}
	}
	return s.catalog.SchemaVersion, s.markStaleLocked()
}

// UpdateFieldRoles replaces the required roles for a field and bumps its
// version, so permission-driven revalidation is immediately detectable.
func (s *Store) UpdateFieldRoles(fieldName string, roles []string) (*model.Field, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.catalog.Tables {
		if f := t.Field(fieldName); f != nil {
			f.Roles = append([]string(nil), roles...)
			f.Version++
			return f, nil
		}
	}
	return nil, fmt.Errorf("field %q not found", fieldName)
}

func bumpVersion(v string) string {
	var n int
	if _, err := fmt.Sscanf(v, "v%d", &n); err != nil {
		return "v2"
	}
	return fmt.Sprintf("v%d", n+1)
}
