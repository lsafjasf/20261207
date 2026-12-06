package service

import (
	"nlqsql/internal/model"
)

// ChangeResult reports what a governance change affected.
type ChangeResult struct {
	SchemaVersion string            `json:"schemaVersion"`
	CatalogHash   string            `json:"catalogHash"`
	StaleQueries  []string          `json:"staleQueries"`
	Revalidated   map[string]string `json:"revalidatedStatuses"`
	Field         *model.Field      `json:"field,omitempty"`
}

// ApplySchemaChange bumps the schema version, optionally deprecates a column,
// marks every old query stale, and archives the event.
func (s *Service) ApplySchemaChange(deprecatedColumn string) (*ChangeResult, error) {
	version, stale := s.store.BumpSchema(deprecatedColumn)
	for _, id := range stale {
		if q, ok := s.store.GetQuery(id); ok {
			_, _ = s.auditor.SaveQuery(q, nil)
		}
	}
	res := &ChangeResult{
		SchemaVersion: version,
		CatalogHash:   s.store.Hash(),
		StaleQueries:  stale,
		Revalidated:   map[string]string{},
	}
	_, _ = s.auditor.Archive("schema_change", res, nil)
	return res, nil
}

// ApplyPermissionChange updates field roles and immediately revalidates all
// stored query plans against the new permission set.
func (s *Service) ApplyPermissionChange(fieldName string, roles []string) (*ChangeResult, error) {
	field, err := s.store.UpdateFieldRoles(fieldName, roles)
	if err != nil {
		return nil, err
	}
	diffs := s.RevalidateAll()
	statuses := map[string]string{}
	for id := range diffs {
		if q, ok := s.store.GetQuery(id); ok {
			statuses[id] = q.Status
		}
	}
	res := &ChangeResult{
		SchemaVersion: s.store.Catalog().SchemaVersion,
		CatalogHash:   s.store.Hash(),
		Revalidated:   statuses,
		Field:         field,
	}
	_, _ = s.auditor.Archive("permission_change", res, nil)
	return res, nil
}

// Catalog exposes the current governed catalog.
func (s *Service) Catalog() *model.Catalog { return s.store.Catalog() }

// Hash exposes the current catalog content hash.
func (s *Service) Hash() string { return s.store.Hash() }

// GetQuery loads a stored query.
func (s *Service) GetQuery(id string) (*model.Query, bool) { return s.store.GetQuery(id) }

// ListQueries lists stored queries.
func (s *Service) ListQueries() []*model.Query { return s.store.ListQueries() }
