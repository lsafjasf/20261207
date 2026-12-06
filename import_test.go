package memoryexport

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const importPurpose = "tenant-migration"

func mustExport(t *testing.T, service *Service, request ExportRequest) []byte {
	t.Helper()
	artifact, err := service.Export(request)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	return artifact.Archive
}

func mustImport(t *testing.T, service *Service, request ImportRequest) *ImportJob {
	t.Helper()
	job, err := service.Import(request)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if job == nil {
		t.Fatal("import returned no job")
	}
	return job
}

func TestImportExistingTombstoneWins(t *testing.T) {
	const tenantID = "tenant-import"
	source := NewService()
	if _, err := source.Store().AddMemory(Memory{
		ID: "mem-target", TenantID: tenantID, OwnerID: MockOwnerID, Scope: ScopePrivate,
		Kind: "note", Title: "incoming", Content: "incoming content", Purposes: []string{importPurpose},
		Version: 1, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	packageBytes := mustExport(t, source, ExportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		Resources: []ResourceKind{ResourceMemories}, MemoryScopes: []Scope{ScopePrivate},
	})

	target := NewService()
	if _, err := target.Store().AddTombstone(Tombstone{
		MemoryID: "mem-target", TenantID: tenantID, Version: 5, DeletedAt: time.Now().UTC(),
		Reason: "deleted before import", Source: "target-local",
	}); err != nil {
		t.Fatal(err)
	}
	job := mustImport(t, target, ImportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		Resources: []ResourceKind{ResourceMemories}, MemoryScopes: []Scope{ScopePrivate},
		PackageBytes: packageBytes,
	})
	if job.Status != ImportStatusFailed || job.ProcessingState != ProcessingFailed {
		t.Fatalf("tombstone-only import status = %s/%s", job.Status, job.ProcessingState)
	}
	if job.Counts.Restored != 0 || job.Counts.Failures == 0 {
		t.Fatalf("unexpected counts: %+v", job.Counts)
	}
	if !failureHasCode(job, "tombstone_wins") {
		t.Fatalf("missing tombstone_wins failure: %+v", job.Failures)
	}
	if _, exists := target.Store().GetMemory(tenantID, "mem-target"); exists {
		t.Fatal("memory was restored despite an existing deletion tombstone")
	}
	if deleted, _ := target.Store().IsTombstoned(tenantID, "mem-target"); !deleted {
		t.Fatal("existing tombstone was lost")
	}
}

func TestImportAppliesVersionedTombstoneBeforeMemory(t *testing.T) {
	const tenantID = "tenant-import"
	source := NewService()
	if _, err := source.Store().AddMemory(Memory{
		ID: "mem-alive", TenantID: tenantID, OwnerID: MockOwnerID, Scope: ScopePrivate,
		Title: "alive", Content: "alive content", Purposes: []string{importPurpose}, Version: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Store().AddTombstone(Tombstone{
		MemoryID: "mem-deleted", TenantID: tenantID, Version: 7, DeletedAt: time.Now().UTC(),
		Reason: "retention", Source: "source-local",
	}); err != nil {
		t.Fatal(err)
	}
	packageBytes := mustExport(t, source, ExportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
	})

	target := NewService()
	if _, err := target.Store().AddMemory(Memory{
		ID: "mem-deleted", TenantID: tenantID, OwnerID: MockOwnerID, Scope: ScopePrivate,
		Title: "resurrect me", Content: "should disappear", Purposes: []string{importPurpose}, Version: 1,
	}); err != nil {
		t.Fatal(err)
	}
	job := mustImport(t, target, ImportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		PackageBytes: packageBytes,
	})
	if job.Status != ImportStatusCompleted {
		t.Fatalf("import status = %s, failures=%+v", job.Status, job.Failures)
	}
	if job.Counts.Tombstones != 1 || job.Counts.Restored == 0 {
		t.Fatalf("unexpected import counts: %+v", job.Counts)
	}
	if deleted, tombstone := target.Store().IsTombstoned(tenantID, "mem-deleted"); !deleted || tombstone.Version != 7 {
		t.Fatalf("imported tombstone is not effective: %+v", tombstone)
	}
	artifact, err := target.Export(ExportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		Resources: []ResourceKind{ResourceMemories}, MemoryScopes: []Scope{ScopePrivate},
	})
	if err != nil {
		t.Fatal(err)
	}
	memories := decodeExportFile[MemoryExport](t, unzipPackage(t, artifact.Archive), "memories.json")
	if len(memories.Records) != 1 || memories.Records[0].ID != "mem-alive" {
		t.Fatalf("tombstoned memory reappeared in export: %+v", memories.Records)
	}
}

func TestImportPurposeMismatchAndScopeTrimming(t *testing.T) {
	const tenantID = "tenant-import"
	source := NewService()
	for _, memory := range []Memory{
		{ID: "mem-private", TenantID: tenantID, OwnerID: MockOwnerID, Scope: ScopePrivate, Title: "private", Content: "private", Purposes: []string{importPurpose}, Version: 1},
		{ID: "mem-team", TenantID: tenantID, OwnerID: "user-bob", Scope: ScopeTeam, Title: "team", Content: "team", Purposes: []string{importPurpose}, Version: 2},
	} {
		if _, err := source.Store().AddMemory(memory); err != nil {
			t.Fatal(err)
		}
	}
	packageBytes := mustExport(t, source, ExportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		Resources: []ResourceKind{ResourceMemories},
	})

	job, err := source.Import(ImportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: "support",
		Resources: []ResourceKind{ResourceMemories}, PackageBytes: packageBytes,
	})
	if err == nil || job == nil {
		t.Fatal("purpose mismatch should reject the package and retain a job")
	}
	if job.Status != ImportStatusFailed || !failureHasCode(job, "purpose_mismatch") {
		t.Fatalf("purpose mismatch job = %+v", job)
	}

	target := NewService()
	job = mustImport(t, target, ImportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		Resources: []ResourceKind{ResourceMemories}, MemoryScopes: []Scope{ScopePrivate},
		PackageBytes: packageBytes,
	})
	if job.Status != ImportStatusPartial {
		t.Fatalf("scope trimmed import status = %s", job.Status)
	}
	if !failureHasCode(job, "memory_scope_not_allowed") {
		t.Fatalf("missing scope failure: %+v", job.Failures)
	}
	if _, exists := target.Store().GetMemory(tenantID, "mem-private"); !exists {
		t.Fatal("in-scope memory was not restored")
	}
	if _, exists := target.Store().GetMemory(tenantID, "mem-team"); exists {
		t.Fatal("out-of-scope memory was restored")
	}
}

func TestMalformedImportRetainsFailureRecord(t *testing.T) {
	service := NewService()
	badManifest := []byte(`{"schema_version":"memory-export/v1","tenant_id":"t1"`)
	archive, err := makeArchive(map[string][]byte{"manifest.json": badManifest}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	job, importErr := service.Import(ImportRequest{
		TenantID: "t1", ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		PackageBytes: archive,
	})
	if importErr == nil || job == nil {
		t.Fatal("malformed package should return both a failed job and an error")
	}
	if job.Status != ImportStatusFailed || job.ProcessingState != ProcessingFailed {
		t.Fatalf("malformed job status = %s/%s", job.Status, job.ProcessingState)
	}
	if len(job.Failures) == 0 || job.Failures[0].RecordedAt.IsZero() {
		t.Fatalf("failure record was not retained: %+v", job.Failures)
	}
}

func TestConflictKeepsBothSourcesUntilReviewed(t *testing.T) {
	const tenantID = "tenant-conflict"
	source, target, packageBytes := conflictFixture(t, tenantID)
	_ = source
	job := mustImport(t, target, ImportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		PackageBytes: packageBytes,
	})
	if job.Status != ImportStatusPendingReview || job.ProcessingState != ProcessingAwaitingReview {
		t.Fatalf("conflict job status = %s/%s", job.Status, job.ProcessingState)
	}
	conflicts, err := target.ListConflicts(job.ID)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("list conflicts: %v, %+v", err, conflicts)
	}
	conflict := conflicts[0]
	if conflict.Status != "pending_review" || conflict.ProcessingStatus != "awaiting_review" ||
		conflict.ResolutionStatus != "unresolved" {
		t.Fatalf("conflict state = %+v", conflict)
	}
	if conflict.Current.Source == "" || conflict.Incoming.Source == "" ||
		len(conflict.Current.Payload) == 0 || len(conflict.Incoming.Payload) == 0 {
		t.Fatalf("conflict lost one of the sources: %+v", conflict)
	}
	current, _ := target.Store().GetMemory(tenantID, "mem-conflict")
	if current.Content != "current content" {
		t.Fatalf("conflicting current record was overwritten: %+v", current)
	}

	resolution, err := target.ResolveConflict(job.ID, conflict.ID, ResolveConflictRequest{
		TenantID: tenantID, ActorID: "reviewer", Role: RoleAdmin, Decision: DecisionKeepCurrent,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Conflict.ProcessingStatus != "kept_current" ||
		resolution.Conflict.ResolutionStatus != "kept_current" {
		t.Fatalf("unexpected keep-current resolution: %+v", resolution.Conflict)
	}
	if resolution.Job.Status != ImportStatusCompleted || resolution.Job.ProcessingState != ProcessingCompleted {
		t.Fatalf("job after review = %+v", resolution.Job)
	}
}

func TestConflictAcceptIncomingStillHonorsTombstone(t *testing.T) {
	const tenantID = "tenant-conflict"
	_, target, packageBytes := conflictFixture(t, tenantID)
	job := mustImport(t, target, ImportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		PackageBytes: packageBytes,
	})
	var conflict *Conflict
	for _, candidate := range target.Store().ListConflicts(job.ID) {
		if candidate.EntityID == "mem-conflict" {
			conflict = candidate
		}
	}
	if conflict == nil {
		t.Fatal("conflict was not created")
	}

	if _, err := target.Store().AddTombstone(Tombstone{
		MemoryID: "mem-conflict", TenantID: tenantID, Version: 99, DeletedAt: time.Now().UTC(),
		Reason: "deleted during review", Source: "target-review",
	}); err != nil {
		t.Fatal(err)
	}
	resolution, err := target.ResolveConflict(job.ID, conflict.ID, ResolveConflictRequest{
		TenantID: tenantID, ActorID: "reviewer", Role: RoleAdmin, Decision: DecisionAcceptIncoming,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Conflict.ProcessingStatus != "rejected" ||
		resolution.Conflict.ResolutionStatus != "tombstone_wins" {
		t.Fatalf("tombstone should reject incoming data: %+v", resolution.Conflict)
	}
	if resolution.Job.Counts.Failures == 0 || !failureHasCode(resolution.Job, "tombstone_wins") {
		t.Fatalf("review failure was not retained: %+v", resolution.Job.Failures)
	}
	current, _ := target.Store().GetMemory(tenantID, "mem-conflict")
	if current.Content != "current content" {
		t.Fatalf("incoming data was restored despite tombstone: %+v", current)
	}
}

func TestConflictAcceptIncomingAppliesReviewedPayload(t *testing.T) {
	const tenantID = "tenant-conflict"
	_, target, packageBytes := conflictFixture(t, tenantID)
	job := mustImport(t, target, ImportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		PackageBytes: packageBytes,
	})
	conflicts, err := target.ListConflicts(job.ID)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("conflicts: %v %+v", err, conflicts)
	}
	resolution, err := target.ResolveConflict(job.ID, conflicts[0].ID, ResolveConflictRequest{
		TenantID: tenantID, ActorID: "reviewer", Role: RoleAdmin, Decision: DecisionAcceptIncoming,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Conflict.ProcessingStatus != "applied" ||
		resolution.Conflict.ResolutionStatus != "accepted_incoming" {
		t.Fatalf("unexpected accept resolution: %+v", resolution.Conflict)
	}
	if resolution.Job.Status != ImportStatusCompleted || resolution.Job.Counts.Restored != 1 {
		t.Fatalf("job after accepted review = %+v", resolution.Job)
	}
	current, exists := target.Store().GetMemory(tenantID, "mem-conflict")
	if !exists || current.Content != "incoming content" || current.Version != 2 {
		t.Fatalf("reviewed incoming memory was not applied: %+v", current)
	}
}

func conflictFixture(t *testing.T, tenantID string) (*Service, *Service, []byte) {
	t.Helper()
	source := NewService()
	if _, err := source.Store().AddMemory(Memory{
		ID: "mem-conflict", TenantID: tenantID, OwnerID: MockOwnerID, Scope: ScopePrivate,
		Kind: "note", Title: "incoming", Content: "incoming content", Purposes: []string{importPurpose},
		Version: 2, UpdatedAt: time.Now().UTC().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	packageBytes := mustExport(t, source, ExportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		Resources: []ResourceKind{ResourceMemories}, MemoryScopes: []Scope{ScopePrivate},
	})
	target := NewService()
	if _, err := target.Store().AddMemory(Memory{
		ID: "mem-conflict", TenantID: tenantID, OwnerID: MockOwnerID, Scope: ScopePrivate,
		Kind: "note", Title: "current", Content: "current content", Purposes: []string{importPurpose},
		Version: 1, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	return source, target, packageBytes
}

func failureHasCode(job *ImportJob, code string) bool {
	for _, failure := range job.Failures {
		if failure.Code == code {
			return true
		}
	}
	return false
}

func TestConflictPayloadsAreJSON(t *testing.T) {
	const tenantID = "tenant-conflict"
	_, target, packageBytes := conflictFixture(t, tenantID)
	job := mustImport(t, target, ImportRequest{
		TenantID: tenantID, ActorID: "admin", Role: RoleAdmin, Purpose: importPurpose,
		PackageBytes: packageBytes,
	})
	conflicts, err := target.ListConflicts(job.ID)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("conflicts: %v %+v", err, conflicts)
	}
	for _, side := range []ConflictSource{conflicts[0].Current, conflicts[0].Incoming} {
		if !json.Valid(side.Payload) {
			t.Fatalf("conflict payload is not JSON: %s", side.Payload)
		}
		if side.SHA256 == "" || side.Version == 0 {
			t.Fatalf("conflict source metadata incomplete: %+v", side)
		}
	}
	if strings.Contains(string(conflicts[0].Current.Payload), "sensitive_fields") {
		t.Fatal("conflict payload leaked local-only fields")
	}
}
