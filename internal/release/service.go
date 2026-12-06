package release

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type Persister interface {
	Save(State) error
}

type ServiceError struct {
	Code    string
	Message string
}

func (e *ServiceError) Error() string {
	return e.Message
}

func newServiceError(code, format string, args ...any) error {
	return &ServiceError{Code: code, Message: fmt.Sprintf(format, args...)}
}

type ReviewRequest struct {
	TenantID    string
	Version     string
	Permissions *[]string
}

type TenantPatch struct {
	Version     *string          `json:"version,omitempty"`
	Features    *map[string]bool `json:"features,omitempty"`
	Permissions *[]string        `json:"permissions,omitempty"`
}

type RetractionRequest struct {
	TenantID   string
	SnapshotID string
	EntryIDs   []string
	Reason     string
}

type cacheEntry struct {
	key      string
	entryIDs []string
	hits     int64
	misses   int64
}

type CacheInfo struct {
	TenantID string `json:"tenant_id"`
	Cached   bool   `json:"cached"`
	ScopeKey string `json:"scope_key,omitempty"`
	Entries  int    `json:"entries"`
	Hits     int64  `json:"hits"`
	Misses   int64  `json:"misses"`
}

type Service struct {
	mu       sync.RWMutex
	state    State
	diffs    []DiffEntry
	diffByID map[string]DiffEntry
	cache    map[string]cacheEntry
	store    Persister
	now      func() time.Time
	newID    func(prefix string) (string, error)
}

func NewService(catalog Catalog, state State, store Persister) (*Service, error) {
	if state.SchemaVersion == 0 {
		state.SchemaVersion = 1
	}
	if state.Tenants == nil {
		state.Tenants = map[string]Tenant{}
	}
	if state.Reviews == nil {
		state.Reviews = map[string]Review{}
	}
	if state.Snapshots == nil {
		state.Snapshots = map[string]Snapshot{}
	}
	if state.Retractions == nil {
		state.Retractions = map[string][]Retraction{}
	}
	if len(state.Tenants) == 0 {
		now := time.Now().UTC()
		for _, tenant := range catalog.Tenants {
			tenant.Features = cloneBoolMap(tenant.Features)
			tenant.Permissions = normalizedSet(tenant.Permissions)
			if tenant.Revision == 0 {
				tenant.Revision = 1
			}
			if tenant.UpdatedAt.IsZero() {
				tenant.UpdatedAt = now
			}
			state.Tenants[tenant.ID] = tenant
		}
	}
	for id, tenant := range state.Tenants {
		if id == "" || tenant.ID != id {
			return nil, newServiceError("invalid_state", "tenant key %q does not match tenant id %q", id, tenant.ID)
		}
		if _, err := parseVersion(tenant.Version); err != nil {
			return nil, newServiceError("invalid_state", "tenant %s has invalid version %q", id, tenant.Version)
		}
		tenant.Features = cloneBoolMap(tenant.Features)
		tenant.Permissions = normalizedSet(tenant.Permissions)
		state.Tenants[id] = tenant
	}

	diffs := append([]DiffEntry(nil), catalog.Diffs...)
	sort.SliceStable(diffs, func(i, j int) bool {
		if diffs[i].Order != diffs[j].Order {
			return diffs[i].Order < diffs[j].Order
		}
		return diffs[i].ID < diffs[j].ID
	})
	diffByID := make(map[string]DiffEntry, len(diffs))
	for _, diff := range diffs {
		if diff.ID == "" {
			return nil, newServiceError("invalid_catalog", "diff id must not be empty")
		}
		if _, exists := diffByID[diff.ID]; exists {
			return nil, newServiceError("invalid_catalog", "duplicate diff id %q", diff.ID)
		}
		if _, err := parseVersion(diff.Version); err != nil {
			return nil, newServiceError("invalid_catalog", "diff %s has invalid version %q", diff.ID, diff.Version)
		}
		if diff.MaxVersion != "" {
			if _, err := parseVersion(diff.MaxVersion); err != nil {
				return nil, newServiceError("invalid_catalog", "diff %s has invalid max version %q", diff.ID, diff.MaxVersion)
			}
			cmp, err := CompareVersions(diff.Version, diff.MaxVersion)
			if err != nil || cmp > 0 {
				return nil, newServiceError("invalid_catalog", "diff %s has an inverted version window", diff.ID)
			}
		}
		diff.TenantIDs = normalizedSet(diff.TenantIDs)
		diff.RequiredFeatures = normalizedSet(diff.RequiredFeatures)
		diff.RequiredPermissions = normalizedSet(diff.RequiredPermissions)
		diffByID[diff.ID] = diff
	}

	service := &Service{
		state:    state,
		diffs:    diffs,
		diffByID: diffByID,
		cache:    map[string]cacheEntry{},
		store:    store,
		now:      func() time.Time { return time.Now().UTC() },
		newID:    randomID,
	}
	return service, nil
}

func cloneBoolMap(input map[string]bool) map[string]bool {
	out := make(map[string]bool, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func randomID(prefix string) (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return prefix + hex.EncodeToString(buf), nil
}

func (s *Service) ListTenants() []Tenant {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Tenant, 0, len(s.state.Tenants))
	for _, tenant := range s.state.Tenants {
		out = append(out, cloneTenant(tenant))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func cloneTenant(tenant Tenant) Tenant {
	tenant.Features = cloneBoolMap(tenant.Features)
	tenant.Permissions = append([]string(nil), tenant.Permissions...)
	return tenant
}

func (s *Service) GetTenant(id string) (Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tenant, ok := s.state.Tenants[id]
	if !ok {
		return Tenant{}, newServiceError("not_found", "tenant %q not found", id)
	}
	return cloneTenant(tenant), nil
}

func (s *Service) UpdateTenant(id string, patch TenantPatch) (Tenant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tenant, ok := s.state.Tenants[id]
	if !ok {
		return Tenant{}, newServiceError("not_found", "tenant %q not found", id)
	}
	updated := cloneTenant(tenant)
	if patch.Version != nil {
		version := strings.TrimSpace(*patch.Version)
		if _, err := parseVersion(version); err != nil {
			return Tenant{}, newServiceError("invalid_version", "invalid tenant version %q", version)
		}
		updated.Version = version
	}
	if patch.Features != nil {
		updated.Features = cloneBoolMap(*patch.Features)
	}
	if patch.Permissions != nil {
		updated.Permissions = normalizedSet(*patch.Permissions)
	}
	updated.Revision = tenant.Revision + 1
	updated.UpdatedAt = s.now()
	previousCache, hadCache := s.cache[id]
	s.state.Tenants[id] = updated
	delete(s.cache, id)
	if err := s.persistLocked(); err != nil {
		s.state.Tenants[id] = tenant
		if hadCache {
			s.cache[id] = previousCache
		}
		return Tenant{}, err
	}
	return cloneTenant(updated), nil
}

func (s *Service) CacheInfo() []CacheInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.state.Tenants))
	for id := range s.state.Tenants {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]CacheInfo, 0, len(ids))
	for _, id := range ids {
		entry, ok := s.cache[id]
		info := CacheInfo{TenantID: id, Cached: ok}
		if ok {
			info.ScopeKey = entry.key
			info.Entries = len(entry.entryIDs)
			info.Hits = entry.hits
			info.Misses = entry.misses
		}
		out = append(out, info)
	}
	return out
}

func enabledFeatures(tenant Tenant) []string {
	out := make([]string, 0, len(tenant.Features))
	for feature, enabled := range tenant.Features {
		if enabled {
			out = append(out, feature)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Service) scopeKeyLocked(tenant Tenant, version string, permissions, features []string) (string, error) {
	scope := struct {
		TenantRevision  int64    `json:"tenant_revision"`
		Version         string   `json:"version"`
		Permissions     []string `json:"permissions"`
		Features        []string `json:"features"`
		RetractionCount int      `json:"retraction_count"`
		CatalogSize     int      `json:"catalog_size"`
	}{
		TenantRevision:  tenant.Revision,
		Version:         version,
		Permissions:     permissions,
		Features:        features,
		RetractionCount: len(s.state.Retractions[tenant.ID]),
		CatalogSize:     len(s.diffs),
	}
	return CanonicalDigest(scope)
}

func (s *Service) retractedEntryIDsLocked(tenantID string) []string {
	out := make([]string, 0)
	for _, retraction := range s.state.Retractions[tenantID] {
		for _, item := range retraction.Diff.Removed {
			out = append(out, item.Entry.ID)
		}
	}
	return normalizedSet(out)
}

func (s *Service) visibleEntryIDsLocked(tenant Tenant, version string, permissions, features []string) []string {
	retracted := s.retractedEntryIDsLocked(tenant.ID)
	ids := make([]string, 0, len(s.diffs))
	for _, diff := range s.diffs {
		if len(diff.TenantIDs) > 0 && !contains(diff.TenantIDs, tenant.ID) {
			continue
		}
		cmp, err := CompareVersions(diff.Version, version)
		if err != nil || cmp > 0 {
			continue
		}
		if diff.MaxVersion != "" {
			cmp, err := CompareVersions(version, diff.MaxVersion)
			if err != nil || cmp > 0 {
				continue
			}
		}
		if contains(retracted, diff.ID) {
			continue
		}
		for _, required := range diff.RequiredFeatures {
			if !contains(features, required) {
				goto next
			}
		}
		for _, required := range diff.RequiredPermissions {
			if !contains(permissions, required) {
				goto next
			}
		}
		ids = append(ids, diff.ID)
	next:
	}
	return ids
}

func (s *Service) BuildReview(request ReviewRequest) (Review, error) {
	if strings.TrimSpace(request.TenantID) == "" {
		return Review{}, newServiceError("invalid_request", "tenant_id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	tenant, ok := s.state.Tenants[request.TenantID]
	if !ok {
		return Review{}, newServiceError("not_found", "tenant %q not found", request.TenantID)
	}
	tenant = cloneTenant(tenant)
	version := strings.TrimSpace(request.Version)
	if version == "" {
		version = tenant.Version
	}
	if _, err := parseVersion(version); err != nil {
		return Review{}, newServiceError("invalid_version", "invalid review version %q", version)
	}
	cmp, err := CompareVersions(version, tenant.Version)
	if err != nil {
		return Review{}, newServiceError("invalid_version", "compare review version: %v", err)
	}
	if cmp > 0 {
		return Review{}, newServiceError("future_version", "version %q is newer than tenant %q version %q", version, tenant.ID, tenant.Version)
	}

	permissions := tenant.Permissions
	if request.Permissions != nil {
		permissions = intersect(tenant.Permissions, *request.Permissions)
	}
	features := enabledFeatures(tenant)
	key, err := s.scopeKeyLocked(tenant, version, permissions, features)
	if err != nil {
		return Review{}, newServiceError("internal", "compute scope key: %v", err)
	}

	var entryIDs []string
	var cacheHit bool
	if cached, ok := s.cache[tenant.ID]; ok && cached.key == key {
		entryIDs = append([]string(nil), cached.entryIDs...)
		cached.hits++
		s.cache[tenant.ID] = cached
		cacheHit = true
	} else {
		hits := int64(0)
		misses := int64(1)
		entryIDs = s.visibleEntryIDsLocked(tenant, version, permissions, features)
		if cached, ok := s.cache[tenant.ID]; ok {
			hits = cached.hits
			cached.misses++
			misses = cached.misses
		}
		s.cache[tenant.ID] = cacheEntry{
			key:      key,
			entryIDs: append([]string(nil), entryIDs...),
			hits:     hits,
			misses:   misses,
		}
	}

	review := Review{
		TenantID: tenant.ID,
		Version:  version,
		Status:   "ready",
		Scope: VisibilityScope{
			TenantID:    tenant.ID,
			Version:     version,
			Features:    append([]string(nil), features...),
			Permissions: append([]string(nil), permissions...),
		},
		CreatedAt: s.now(),
		CacheHit:  cacheHit,
	}
	id, err := s.newID("rev_")
	if err != nil {
		return Review{}, newServiceError("internal", "generate review id: %v", err)
	}
	review.ID = id
	review.Items = s.buildItemsLocked(id, entryIDs)
	s.state.Reviews[id] = review
	if err := s.persistLocked(); err != nil {
		delete(s.state.Reviews, id)
		return Review{}, err
	}
	return cloneReview(review), nil
}

func (s *Service) buildItemsLocked(reviewID string, entryIDs []string) []ReviewItem {
	items := make([]ReviewItem, 0, len(entryIDs))
	for i, entryID := range entryIDs {
		diff, ok := s.diffByID[entryID]
		if !ok {
			continue
		}
		items = append(items, ReviewItem{
			Position:   i + 1,
			Entry:      cloneDiff(diff),
			Preview:    BuildPreview(diff),
			PreviewURL: fmt.Sprintf("/api/reviews/%s/items/%s", reviewID, diff.ID),
		})
	}
	return items
}

func cloneDiff(diff DiffEntry) DiffEntry {
	diff.TenantIDs = append([]string(nil), diff.TenantIDs...)
	diff.RequiredFeatures = append([]string(nil), diff.RequiredFeatures...)
	diff.RequiredPermissions = append([]string(nil), diff.RequiredPermissions...)
	return diff
}

func cloneItem(item ReviewItem) ReviewItem {
	item.Entry = cloneDiff(item.Entry)
	return item
}

func cloneReview(review Review) Review {
	review.Scope.Features = append([]string(nil), review.Scope.Features...)
	review.Scope.Permissions = append([]string(nil), review.Scope.Permissions...)
	review.Items = append([]ReviewItem(nil), review.Items...)
	for i := range review.Items {
		review.Items[i] = cloneItem(review.Items[i])
	}
	return review
}

func (s *Service) GetReview(id string) (Review, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	review, ok := s.state.Reviews[id]
	if !ok {
		return Review{}, newServiceError("not_found", "review %q not found", id)
	}
	return cloneReview(review), nil
}

func (s *Service) GetReviewItem(reviewID, entryID string) (ReviewItem, error) {
	review, err := s.GetReview(reviewID)
	if err != nil {
		return ReviewItem{}, err
	}
	for _, item := range review.Items {
		if item.Entry.ID == entryID {
			return item, nil
		}
	}
	return ReviewItem{}, newServiceError("not_found", "entry %q is not in review %q", entryID, reviewID)
}

func (s *Service) SendReview(id string) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	review, ok := s.state.Reviews[id]
	if !ok {
		return Snapshot{}, newServiceError("not_found", "review %q not found", id)
	}
	if review.Status == "sent" || review.SnapshotID != "" {
		return Snapshot{}, newServiceError("already_sent", "release notes for review %q were already sent and are immutable", id)
	}
	if _, exists := s.state.Snapshots[review.SnapshotID]; review.SnapshotID != "" && exists {
		return Snapshot{}, newServiceError("already_sent", "review %q already has a snapshot", id)
	}

	snapshotID, err := s.newID("snap_")
	if err != nil {
		return Snapshot{}, newServiceError("internal", "generate snapshot id: %v", err)
	}
	items := append([]ReviewItem(nil), review.Items...)
	for i := range items {
		items[i] = cloneItem(items[i])
	}
	snapshot := Snapshot{
		ID:        snapshotID,
		ReviewID:  review.ID,
		TenantID:  review.TenantID,
		Version:   review.Version,
		Status:    "sent",
		Scope:     review.Scope,
		Items:     items,
		SentAt:    s.now(),
		Immutable: true,
	}
	snapshot.Scope.Features = append([]string(nil), review.Scope.Features...)
	snapshot.Scope.Permissions = append([]string(nil), review.Scope.Permissions...)
	digest, err := CanonicalDigest(struct {
		TenantID string          `json:"tenant_id"`
		Version  string          `json:"version"`
		Scope    VisibilityScope `json:"scope"`
		Items    []ReviewItem    `json:"items"`
	}{snapshot.TenantID, snapshot.Version, snapshot.Scope, snapshot.Items})
	if err != nil {
		return Snapshot{}, newServiceError("internal", "digest snapshot: %v", err)
	}
	snapshot.Digest = digest

	previousReview := cloneReview(review)
	review.Status = "sent"
	review.SnapshotID = snapshotID
	s.state.Reviews[id] = review
	s.state.Snapshots[snapshotID] = snapshot
	if err := s.persistLocked(); err != nil {
		s.state.Reviews[id] = previousReview
		delete(s.state.Snapshots, snapshotID)
		return Snapshot{}, err
	}
	return cloneSnapshot(snapshot), nil
}

func cloneSnapshot(snapshot Snapshot) Snapshot {
	snapshot.Scope.Features = append([]string(nil), snapshot.Scope.Features...)
	snapshot.Scope.Permissions = append([]string(nil), snapshot.Scope.Permissions...)
	snapshot.Items = append([]ReviewItem(nil), snapshot.Items...)
	for i := range snapshot.Items {
		snapshot.Items[i] = cloneItem(snapshot.Items[i])
	}
	return snapshot
}

func (s *Service) GetSnapshot(id string) (Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot, ok := s.state.Snapshots[id]
	if !ok {
		return Snapshot{}, newServiceError("not_found", "snapshot %q not found", id)
	}
	return cloneSnapshot(snapshot), nil
}

func (s *Service) Retract(request RetractionRequest) (Retraction, error) {
	if strings.TrimSpace(request.TenantID) == "" {
		return Retraction{}, newServiceError("invalid_request", "tenant_id is required")
	}
	if strings.TrimSpace(request.SnapshotID) == "" {
		return Retraction{}, newServiceError("invalid_request", "snapshot_id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.state.Tenants[request.TenantID]; !ok {
		return Retraction{}, newServiceError("not_found", "tenant %q not found", request.TenantID)
	}
	snapshot, ok := s.state.Snapshots[request.SnapshotID]
	if !ok {
		return Retraction{}, newServiceError("not_found", "snapshot %q not found", request.SnapshotID)
	}
	if snapshot.TenantID != request.TenantID {
		return Retraction{}, newServiceError("forbidden", "snapshot %q belongs to tenant %q", snapshot.ID, snapshot.TenantID)
	}

	alreadyRetracted := s.retractedEntryIDsLocked(request.TenantID)
	requested := make(map[string]struct{})
	if len(request.EntryIDs) == 0 {
		for _, item := range snapshot.Items {
			if contains(alreadyRetracted, item.Entry.ID) {
				continue
			}
			requested[item.Entry.ID] = struct{}{}
		}
	} else {
		known := make(map[string]struct{}, len(snapshot.Items))
		for _, item := range snapshot.Items {
			known[item.Entry.ID] = struct{}{}
		}
		for _, rawID := range request.EntryIDs {
			id := strings.TrimSpace(rawID)
			if id == "" {
				continue
			}
			if _, exists := known[id]; !exists {
				return Retraction{}, newServiceError("invalid_request", "entry %q is not present in snapshot %q", id, snapshot.ID)
			}
			if contains(alreadyRetracted, id) {
				return Retraction{}, newServiceError("conflict", "entry %q was already retracted for tenant %q", id, request.TenantID)
			}
			requested[id] = struct{}{}
		}
	}
	if len(requested) == 0 {
		return Retraction{}, newServiceError("invalid_request", "no entries selected for retraction")
	}

	removed := make([]ReviewItem, 0, len(requested))
	retained := make([]ReviewItem, 0, len(snapshot.Items)-len(requested))
	entryIDs := make([]string, 0, len(requested))
	for _, item := range snapshot.Items {
		if _, selected := requested[item.Entry.ID]; selected {
			removed = append(removed, cloneItem(item))
			entryIDs = append(entryIDs, item.Entry.ID)
			continue
		}
		retained = append(retained, cloneItem(item))
	}
	id, err := s.newID("ret_")
	if err != nil {
		return Retraction{}, newServiceError("internal", "generate retraction id: %v", err)
	}
	record := Retraction{
		ID:         id,
		TenantID:   request.TenantID,
		SnapshotID: snapshot.ID,
		EntryIDs:   entryIDs,
		Reason:     strings.TrimSpace(request.Reason),
		CreatedAt:  s.now(),
		Diff: RetractionDiff{
			Removed:  removed,
			Retained: retained,
		},
	}
	previousList := append([]Retraction(nil), s.state.Retractions[request.TenantID]...)
	s.state.Retractions[request.TenantID] = append(previousList, record)
	delete(s.cache, request.TenantID)
	if err := s.persistLocked(); err != nil {
		s.state.Retractions[request.TenantID] = previousList
		return Retraction{}, err
	}
	return cloneRetraction(record), nil
}

func cloneRetraction(record Retraction) Retraction {
	record.EntryIDs = append([]string(nil), record.EntryIDs...)
	record.Diff.Removed = append([]ReviewItem(nil), record.Diff.Removed...)
	record.Diff.Retained = append([]ReviewItem(nil), record.Diff.Retained...)
	for i := range record.Diff.Removed {
		record.Diff.Removed[i] = cloneItem(record.Diff.Removed[i])
	}
	for i := range record.Diff.Retained {
		record.Diff.Retained[i] = cloneItem(record.Diff.Retained[i])
	}
	return record
}

func (s *Service) ListRetractions(tenantID string) ([]Retraction, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.state.Tenants[tenantID]; !ok {
		return nil, newServiceError("not_found", "tenant %q not found", tenantID)
	}
	records := s.state.Retractions[tenantID]
	out := make([]Retraction, 0, len(records))
	for _, record := range records {
		out = append(out, cloneRetraction(record))
	}
	return out, nil
}

func (s *Service) persistLocked() error {
	if s.store == nil {
		return nil
	}
	if err := s.store.Save(s.state); err != nil {
		return newServiceError("persistence_failed", "persist release state: %v", err)
	}
	return nil
}
