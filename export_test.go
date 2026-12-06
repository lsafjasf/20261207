package memoryexport

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func unzipPackage(t *testing.T, payload []byte) map[string][]byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	files := make(map[string][]byte, len(reader.File))
	for _, entry := range reader.File {
		file, err := entry.Open()
		if err != nil {
			t.Fatalf("open %s: %v", entry.Name, err)
		}
		content := new(bytes.Buffer)
		if _, err := content.ReadFrom(file); err != nil {
			t.Fatalf("read %s: %v", entry.Name, err)
		}
		file.Close()
		files[entry.Name] = content.Bytes()
	}
	return files
}

func decodeExportFile[T any](t *testing.T, files map[string][]byte, name string) ExportFile[T] {
	t.Helper()
	payload, ok := files[name]
	if !ok {
		t.Fatalf("missing export file %s", name)
	}
	var file ExportFile[T]
	if err := json.Unmarshal(payload, &file); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return file
}

func TestExportTrimsByTenantRoleAndScope(t *testing.T) {
	service := NewService()
	if err := service.SeedMock(MockTenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Store().AddMemory(Memory{
		ID: "mem-other-tenant", TenantID: "tenant-other", OwnerID: MockOwnerID, Scope: ScopePrivate,
		Title: "other", Content: "other tenant data", Purposes: []string{MockPurpose},
	}); err != nil {
		t.Fatal(err)
	}

	member, err := service.Export(ExportRequest{
		TenantID: MockTenantID, ActorID: MockOwnerID, Role: RoleMember, Purpose: MockPurpose,
		Resources: []ResourceKind{ResourceMemories}, MemoryScopes: []Scope{ScopePrivate},
	})
	if err != nil {
		t.Fatalf("member export: %v", err)
	}
	files := unzipPackage(t, member.Archive)
	memories := decodeExportFile[MemoryExport](t, files, "memories.json")
	if len(memories.Records) != 1 || memories.Records[0].ID != "mem-private-alice" {
		t.Fatalf("member private export leaked or trimmed incorrectly: %+v", memories.Records)
	}
	if !strings.Contains(string(files["manifest.json"]), `"memory_scopes": [`) {
		t.Fatal("manifest should explain trimmed memory scopes")
	}

	viewer, err := service.Export(ExportRequest{
		TenantID: MockTenantID, ActorID: "user-bob", Role: RoleViewer, Purpose: MockPurpose,
	})
	if err != nil {
		t.Fatalf("viewer export: %v", err)
	}
	viewerFiles := unzipPackage(t, viewer.Archive)
	viewerMemories := decodeExportFile[MemoryExport](t, viewerFiles, "memories.json")
	if len(viewerMemories.Records) != 0 {
		t.Fatalf("viewer without owned private memory should get no records: %+v", viewerMemories.Records)
	}

	auditor, err := service.Export(ExportRequest{
		TenantID: MockTenantID, ActorID: "auditor-1", Role: RoleAuditor, Purpose: MockPurpose,
	})
	if err != nil {
		t.Fatalf("auditor export: %v", err)
	}
	auditorFiles := unzipPackage(t, auditor.Archive)
	if _, exists := auditorFiles["memories.json"]; exists {
		t.Fatal("auditor must not export memory contents")
	}
	if _, exists := auditorFiles["validation_runs.json"]; !exists {
		t.Fatal("auditor should export validation results")
	}

	if _, err := service.Export(ExportRequest{
		TenantID: MockTenantID, ActorID: MockOwnerID, Role: RoleMember, Purpose: MockPurpose,
		Resources: []ResourceKind{ResourceValidationRuns},
	}); err == nil {
		t.Fatal("member must not export validation records")
	}

	otherTenant, err := service.Export(ExportRequest{
		TenantID: "tenant-other", ActorID: "admin-other", Role: RoleAdmin, Purpose: MockPurpose,
	})
	if err != nil {
		t.Fatalf("other tenant export: %v", err)
	}
	otherFiles := unzipPackage(t, otherTenant.Archive)
	otherMemories := decodeExportFile[MemoryExport](t, otherFiles, "memories.json")
	if len(otherMemories.Records) != 1 || otherMemories.Records[0].ID != "mem-other-tenant" {
		t.Fatalf("tenant boundary failed: %+v", otherMemories.Records)
	}
}

func TestExportFieldPurposeAndSensitiveRedaction(t *testing.T) {
	service := NewService()
	if err := service.SeedMock(MockTenantID); err != nil {
		t.Fatal(err)
	}
	artifact, err := service.Export(ExportRequest{
		TenantID: MockTenantID, ActorID: "admin-1", Role: RoleAdmin, Purpose: MockPurpose,
	})
	if err != nil {
		t.Fatal(err)
	}
	files := unzipPackage(t, artifact.Archive)
	if artifact.Manifest.SchemaVersion != exportSchemaVersion {
		t.Fatalf("schema version = %q", artifact.Manifest.SchemaVersion)
	}
	if len(artifact.Manifest.FieldCatalog) == 0 {
		t.Fatal("field catalog must explain exported fields")
	}
	for _, field := range artifact.Manifest.FieldCatalog {
		if field.Path == "" || field.Purpose == "" || field.Sensitivity == "" {
			t.Fatalf("incomplete field purpose entry: %+v", field)
		}
	}
	for _, file := range artifact.Manifest.Files {
		content := files[file.Path]
		if digestBytes(content) != file.SHA256 {
			t.Fatalf("checksum mismatch for %s", file.Path)
		}
	}

	rawSecrets := []string{
		"sk-local-mock-0123456789abcdef",
		"mock.alice@example.test",
		"sk-local-mock-validation-0123456789",
		"local-mock-token-0123456789",
		"mock.validation@example.test",
	}
	joined := strings.Builder{}
	for name, payload := range files {
		joined.WriteString(name)
		joined.Write(payload)
	}
	for _, secret := range rawSecrets {
		if strings.Contains(joined.String(), secret) {
			t.Fatalf("raw sensitive sample leaked into export: %s", secret)
		}
	}
	if !strings.Contains(joined.String(), "[REDACTED:email]") || !strings.Contains(joined.String(), "[REDACTED]") {
		t.Fatal("redaction markers are missing from export")
	}
}

func TestVersionedTombstoneAndAuthorizationSnapshots(t *testing.T) {
	service := NewService()
	if err := service.SeedMock(MockTenantID); err != nil {
		t.Fatal(err)
	}
	artifact, err := service.Export(ExportRequest{
		TenantID: MockTenantID, ActorID: "admin-1", Role: RoleAdmin, Purpose: MockPurpose,
	})
	if err != nil {
		t.Fatal(err)
	}
	files := unzipPackage(t, artifact.Archive)
	expected := []string{
		"snapshots/tombstones/tombstones-v000001.json",
		"snapshots/tombstones/tombstones-v000002.json",
		"snapshots/authorizations/authorizations-v000001.json",
		"snapshots/authorizations/authorizations-v000002.json",
	}
	for _, name := range expected {
		if _, ok := files[name]; !ok {
			t.Fatalf("missing versioned snapshot %s", name)
		}
	}
	tombstone := decodeExportFile[Tombstone](t, files, expected[0])
	if tombstone.Version != 1 || tombstone.Records[0].MemoryID != "mem-deleted-old" {
		t.Fatalf("unexpected tombstone snapshot: %+v", tombstone)
	}
	authorizations := decodeExportFile[AuthorizationGrant](t, files, expected[2])
	if authorizations.Version != 1 || len(authorizations.Records) != 2 {
		t.Fatalf("unexpected authorization snapshot: %+v", authorizations)
	}

	validation := decodeExportFile[ValidationRunExport](t, files, "validation_runs.json")
	if len(validation.Records) != 2 {
		t.Fatalf("validation record count = %d", len(validation.Records))
	}
	var sensitive ValidationRunExport
	for _, record := range validation.Records {
		if record.ID == "val-tombstone-priority" {
			sensitive = record
		}
	}
	if sensitive.ID == "" {
		t.Fatal("sensitive validation record is missing")
	}
	if sensitive.ExecutionResult["email"] != "[REDACTED:email]" {
		t.Fatalf("email was not redacted: %#v", sensitive.ExecutionResult["email"])
	}
	if sensitive.ExecutionResult["api_token"] != "[REDACTED]" {
		t.Fatalf("token was not redacted: %#v", sensitive.ExecutionResult["api_token"])
	}
	if strings.Contains(sensitive.ResultPreview, "mock.validation@example.test") ||
		strings.Contains(sensitive.ResultPreview, "sk-local-mock-validation") {
		t.Fatalf("preview leaked sensitive values: %s", sensitive.ResultPreview)
	}
	if sensitive.Status != "passed" || sensitive.Check != "deletion-tombstone-priority" {
		t.Fatalf("execution result was not retained: %+v", sensitive)
	}
}

func TestExportScopeFiltersValidationAndAuthorization(t *testing.T) {
	service := NewService()
	if err := service.SeedMock(MockTenantID); err != nil {
		t.Fatal(err)
	}
	artifact, err := service.Export(ExportRequest{
		TenantID: MockTenantID, ActorID: "admin-1", Role: RoleAdmin, Purpose: MockPurpose,
		Resources:    []ResourceKind{ResourceValidationRuns, ResourceAuthorizations},
		MemoryScopes: []Scope{ScopePrivate},
	})
	if err != nil {
		t.Fatal(err)
	}
	files := unzipPackage(t, artifact.Archive)
	validations := decodeExportFile[ValidationRunExport](t, files, "validation_runs.json")
	if len(validations.Records) != 0 {
		t.Fatalf("private-only export retained broader validation scopes: %+v", validations.Records)
	}
	authorizations := decodeExportFile[AuthorizationGrant](t, files, "snapshots/authorizations/authorizations-v000001.json")
	if len(authorizations.Records) != 1 || authorizations.Records[0].ID != "auth-alice-v1" {
		t.Fatalf("authorization scope was not trimmed: %+v", authorizations.Records)
	}
	if _, exists := files["snapshots/authorizations/authorizations-v000002.json"]; exists {
		t.Fatal("broader authorization version should be excluded from private-only export")
	}
}
