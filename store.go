package memoryexport

import (
	"encoding/json"
	"sort"
	"sync"
	"time"
)

type Store struct {
	mu sync.RWMutex

	version        uint64
	memories       map[string]Memory
	validations    map[string]ValidationRun
	tombstones     map[string]Tombstone
	authorizations map[string]AuthorizationGrant
	artifacts      map[string]*ExportArtifact
	jobs           map[string]*ImportJob
	conflicts      map[string]*Conflict
}

func NewStore() *Store {
	return &Store{
		memories:       make(map[string]Memory),
		validations:    make(map[string]ValidationRun),
		tombstones:     make(map[string]Tombstone),
		authorizations: make(map[string]AuthorizationGrant),
		artifacts:      make(map[string]*ExportArtifact),
		jobs:           make(map[string]*ImportJob),
		conflicts:      make(map[string]*Conflict),
	}
}

func recordKey(tenantID, id string) string {
	return tenantID + "\x00" + id
}

func tombstoneKey(tombstone Tombstone) string {
	return recordKey(tombstone.TenantID, tombstone.MemoryID) + "\x00" + timeKey(tombstone.Version) + "\x00" + tombstone.Source
}

func timeKey(version uint64) string {
	return string(rune(version>>56)) + string(rune(version>>48)) + string(rune(version>>40)) +
		string(rune(version>>32)) + string(rune(version>>24)) + string(rune(version>>16)) +
		string(rune(version>>8)) + string(rune(version))
}

func (s *Store) nextVersionLocked() uint64 {
	s.version++
	return s.version
}

func (s *Store) observeVersionLocked(version uint64) {
	if version > s.version {
		s.version = version
	}
}

func (s *Store) AddMemory(memory Memory) (Memory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if memory.ID == "" {
		memory.ID = newID("mem")
	}
	if memory.TenantID == "" {
		return Memory{}, apiError("tenant_required", "tenant_id is required", 400)
	}
	if memory.Scope == "" {
		memory.Scope = ScopePrivate
	}
	if memory.Version == 0 {
		memory.Version = s.nextVersionLocked()
	} else {
		s.observeVersionLocked(memory.Version)
	}
	now := time.Now().UTC()
	if memory.CreatedAt.IsZero() {
		memory.CreatedAt = now
	}
	if memory.UpdatedAt.IsZero() {
		memory.UpdatedAt = now
	}
	memory.Purposes = sortedStrings(memory.Purposes)
	memory.SensitiveFields = cloneStringMap(memory.SensitiveFields)
	s.memories[recordKey(memory.TenantID, memory.ID)] = memory
	return cloneMemory(memory), nil
}

func (s *Store) AddValidationRun(run ValidationRun) (ValidationRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if run.ID == "" {
		run.ID = newID("val")
	}
	if run.TenantID == "" {
		return ValidationRun{}, apiError("tenant_required", "tenant_id is required", 400)
	}
	if run.Scope == "" {
		run.Scope = ScopePrivate
	}
	if run.Version == 0 {
		run.Version = s.nextVersionLocked()
	} else {
		s.observeVersionLocked(run.Version)
	}
	if run.ExecutedAt.IsZero() {
		run.ExecutedAt = time.Now().UTC()
	}
	run.Purposes = sortedStrings(run.Purposes)
	s.validations[recordKey(run.TenantID, run.ID)] = run
	return cloneValidationRun(run), nil
}

func (s *Store) AddTombstone(tombstone Tombstone) (Tombstone, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tombstone.TenantID == "" || tombstone.MemoryID == "" {
		return Tombstone{}, apiError("tombstone_invalid", "tenant_id and memory_id are required", 400)
	}
	if tombstone.Version == 0 {
		tombstone.Version = s.nextVersionLocked()
	} else {
		s.observeVersionLocked(tombstone.Version)
	}
	if tombstone.DeletedAt.IsZero() {
		tombstone.DeletedAt = time.Now().UTC()
	}
	if tombstone.Source == "" {
		tombstone.Source = "local"
	}
	s.tombstones[tombstoneKey(tombstone)] = tombstone
	return tombstone, nil
}

func (s *Store) AddAuthorizationGrant(grant AuthorizationGrant) (AuthorizationGrant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if grant.ID == "" {
		grant.ID = newID("auth")
	}
	if grant.TenantID == "" {
		return AuthorizationGrant{}, apiError("tenant_required", "tenant_id is required", 400)
	}
	if grant.Version == 0 {
		grant.Version = s.nextVersionLocked()
	} else {
		s.observeVersionLocked(grant.Version)
	}
	if grant.GrantedAt.IsZero() {
		grant.GrantedAt = time.Now().UTC()
	}
	grant.MemoryScopes = cloneScopeSlice(grant.MemoryScopes)
	grant.Purposes = sortedStrings(grant.Purposes)
	key := recordKey(grant.TenantID, grant.ID) + "\x00" + timeKey(grant.Version)
	s.authorizations[key] = grant
	return grant, nil
}

func (s *Store) IsTombstoned(tenantID, memoryID string) (bool, Tombstone) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var latest Tombstone
	for _, tombstone := range s.tombstones {
		if tombstone.TenantID == tenantID && tombstone.MemoryID == memoryID {
			if latest.Version == 0 || tombstone.Version > latest.Version {
				latest = tombstone
			}
		}
	}
	return latest.Version != 0, latest
}

func (s *Store) SnapshotExportData(tenantID string) ([]Memory, []ValidationRun, []Tombstone, []AuthorizationGrant) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	memories := make([]Memory, 0)
	validations := make([]ValidationRun, 0)
	tombstones := make([]Tombstone, 0)
	authorizations := make([]AuthorizationGrant, 0)
	for _, memory := range s.memories {
		if memory.TenantID == tenantID {
			memories = append(memories, cloneMemory(memory))
		}
	}
	for _, run := range s.validations {
		if run.TenantID == tenantID {
			validations = append(validations, cloneValidationRun(run))
		}
	}
	for _, tombstone := range s.tombstones {
		if tombstone.TenantID == tenantID {
			tombstones = append(tombstones, tombstone)
		}
	}
	for _, grant := range s.authorizations {
		if grant.TenantID == tenantID {
			authorizations = append(authorizations, cloneAuthorizationGrant(grant))
		}
	}
	sort.Slice(memories, func(i, j int) bool { return memories[i].ID < memories[j].ID })
	sort.Slice(validations, func(i, j int) bool { return validations[i].ID < validations[j].ID })
	sort.Slice(tombstones, func(i, j int) bool { return tombstones[i].Version < tombstones[j].Version })
	sort.Slice(authorizations, func(i, j int) bool { return authorizations[i].Version < authorizations[j].Version })
	return memories, validations, tombstones, authorizations
}

func (s *Store) GetMemory(tenantID, memoryID string) (Memory, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	memory, ok := s.memories[recordKey(tenantID, memoryID)]
	if !ok {
		return Memory{}, false
	}
	return cloneMemory(memory), true
}

func (s *Store) GetValidationRun(tenantID, runID string) (ValidationRun, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.validations[recordKey(tenantID, runID)]
	if !ok {
		return ValidationRun{}, false
	}
	return cloneValidationRun(run), true
}

func (s *Store) GetAuthorizationGrant(tenantID, grantID string) (AuthorizationGrant, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var latest AuthorizationGrant
	for _, grant := range s.authorizations {
		if grant.TenantID != tenantID || grant.ID != grantID {
			continue
		}
		if latest.Version == 0 || grant.Version > latest.Version {
			latest = grant
		}
	}
	return cloneAuthorizationGrant(latest), latest.Version != 0
}

func (s *Store) GetAuthorizationGrantVersion(tenantID, grantID string, version uint64) (AuthorizationGrant, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	grant, ok := s.authorizations[recordKey(tenantID, grantID)+"\x00"+timeKey(version)]
	if !ok {
		return AuthorizationGrant{}, false
	}
	return cloneAuthorizationGrant(grant), true
}

func (s *Store) PutArtifact(artifact *ExportArtifact) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.artifacts[artifact.ID] = cloneArtifact(artifact)
}

func (s *Store) GetArtifact(id string) (*ExportArtifact, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	artifact, ok := s.artifacts[id]
	if !ok {
		return nil, false
	}
	return cloneArtifact(artifact), true
}

func cloneMemory(memory Memory) Memory {
	memory.Purposes = cloneStringSlice(memory.Purposes)
	memory.SensitiveFields = cloneStringMap(memory.SensitiveFields)
	return memory
}

func cloneValidationRun(run ValidationRun) ValidationRun {
	run.Purposes = cloneStringSlice(run.Purposes)
	run.ExecutionResult = cloneAnyMap(run.ExecutionResult)
	return run
}

func cloneAuthorizationGrant(grant AuthorizationGrant) AuthorizationGrant {
	grant.MemoryScopes = cloneScopeSlice(grant.MemoryScopes)
	grant.Purposes = cloneStringSlice(grant.Purposes)
	return grant
}

func cloneArtifact(artifact *ExportArtifact) *ExportArtifact {
	if artifact == nil {
		return nil
	}
	clone := *artifact
	clone.Archive = append([]byte(nil), artifact.Archive...)
	clone.Files = make(map[string][]byte, len(artifact.Files))
	for key, value := range artifact.Files {
		clone.Files[key] = append([]byte(nil), value...)
	}
	clone.Manifest.Resources = cloneResourceSlice(artifact.Manifest.Resources)
	clone.Manifest.MemoryScopes = cloneScopeSlice(artifact.Manifest.MemoryScopes)
	clone.Manifest.Files = append([]PackageFile(nil), artifact.Manifest.Files...)
	clone.Manifest.FieldCatalog = append([]FieldPurpose(nil), artifact.Manifest.FieldCatalog...)
	clone.Manifest.ExcludedFields = append([]FieldPurpose(nil), artifact.Manifest.ExcludedFields...)
	clone.Manifest.Counts = make(map[string]int, len(artifact.Manifest.Counts))
	for key, value := range artifact.Manifest.Counts {
		clone.Manifest.Counts[key] = value
	}
	return &clone
}

func cloneStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	clone := make(map[string]string, len(values))
	for key, value := range values {
		clone[key] = value
	}
	return clone
}

func cloneAnyMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	payload, err := json.Marshal(values)
	if err != nil {
		return nil
	}
	var clone map[string]any
	if err := json.Unmarshal(payload, &clone); err != nil {
		return nil
	}
	return clone
}
