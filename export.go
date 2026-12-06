package memoryexport

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"time"
)

const exportSchemaVersion = "memory-export/v1"

func (s *Service) Export(request ExportRequest) (*ExportArtifact, error) {
	if err := validateIdentity(request.TenantID, request.ActorID, request.Role); err != nil {
		return nil, err
	}
	if err := validatePurpose(request.Purpose); err != nil {
		return nil, err
	}
	resources, scopes, err := resolveExportPolicy(request.Role, request.Resources, request.MemoryScopes)
	if err != nil {
		return nil, err
	}

	memories, validations, tombstones, authorizations := s.store.SnapshotExportData(request.TenantID)
	deletedIDs := make(map[string]struct{}, len(tombstones))
	for _, tombstone := range tombstones {
		deletedIDs[tombstone.MemoryID] = struct{}{}
	}
	exportMemories := make([]MemoryExport, 0, len(memories))
	for i := range memories {
		memory := &memories[i]
		if _, deleted := deletedIDs[memory.ID]; deleted {
			continue
		}
		if !canReadMemory(request.Role, request.ActorID, memory, scopes) {
			continue
		}
		if !containsPurpose(memory.Purposes, request.Purpose) {
			continue
		}
		content := redactText(memory.Content)
		exportMemories = append(exportMemories, MemoryExport{
			ID:            memory.ID,
			TenantID:      memory.TenantID,
			OwnerID:       memory.OwnerID,
			Scope:         memory.Scope,
			Kind:          memory.Kind,
			Title:         redactText(memory.Title),
			Content:       content,
			ContentSHA256: digestBytes([]byte(content)),
			Purpose:       request.Purpose,
			Version:       memory.Version,
			UpdatedAt:     memory.UpdatedAt.UTC(),
		})
	}

	exportValidations := make([]ValidationRunExport, 0, len(validations))
	if containsResource(resources, ResourceValidationRuns) {
		for i := range validations {
			run := &validations[i]
			if !containsScope(scopes, run.Scope) {
				continue
			}
			if !containsPurpose(run.Purposes, request.Purpose) {
				continue
			}
			redacted := redactMap(run.ExecutionResult)
			exportValidations = append(exportValidations, ValidationRunExport{
				ID:              run.ID,
				TenantID:        run.TenantID,
				OwnerID:         run.OwnerID,
				Scope:           run.Scope,
				Check:           run.Check,
				Status:          run.Status,
				ExecutionResult: redacted,
				ResultPreview:   redactedPreview(redacted, 512),
				ResultSHA256:    digestValue(redacted),
				Purpose:         request.Purpose,
				Version:         run.Version,
				ExecutedAt:      run.ExecutedAt.UTC(),
			})
		}
	}

	exportTombstones := make([]Tombstone, 0, len(tombstones))
	if containsResource(resources, ResourceTombstones) {
		for _, tombstone := range tombstones {
			exportTombstones = append(exportTombstones, tombstone)
		}
	}

	exportAuthorizations := make([]AuthorizationGrant, 0, len(authorizations))
	if containsResource(resources, ResourceAuthorizations) {
		for _, grant := range authorizations {
			if !allScopesAllowed(scopes, grant.MemoryScopes) {
				continue
			}
			if !containsPurpose(grant.Purposes, request.Purpose) {
				continue
			}
			exportAuthorizations = append(exportAuthorizations, grant)
		}
	}

	createdAt := s.now().UTC()
	packageID := newID("pkg")
	files := make(map[string][]byte)
	fileMeta := make([]PackageFile, 0)
	counts := map[string]int{
		string(ResourceMemories):       len(exportMemories),
		string(ResourceValidationRuns): len(exportValidations),
		string(ResourceTombstones):     len(exportTombstones),
		string(ResourceAuthorizations): len(exportAuthorizations),
	}

	if containsResource(resources, ResourceMemories) {
		payload, err := marshalIndented(ExportFile[MemoryExport]{
			SchemaVersion: exportSchemaVersion,
			TenantID:      request.TenantID,
			Purpose:       request.Purpose,
			Records:       exportMemories,
		})
		if err != nil {
			return nil, err
		}
		files["memories.json"] = payload
		fileMeta = append(fileMeta, PackageFile{Path: "memories.json", SHA256: digestBytes(payload), Records: len(exportMemories)})
	}
	if containsResource(resources, ResourceValidationRuns) {
		payload, err := marshalIndented(ExportFile[ValidationRunExport]{
			SchemaVersion: exportSchemaVersion,
			TenantID:      request.TenantID,
			Purpose:       request.Purpose,
			Records:       exportValidations,
		})
		if err != nil {
			return nil, err
		}
		files["validation_runs.json"] = payload
		fileMeta = append(fileMeta, PackageFile{Path: "validation_runs.json", SHA256: digestBytes(payload), Records: len(exportValidations)})
	}
	fileMeta = appendVersionedTombstoneFiles(files, fileMeta, exportTombstones, request)
	fileMeta = appendVersionedAuthorizationFiles(files, fileMeta, exportAuthorizations, request)

	manifest := Manifest{
		SchemaVersion:  exportSchemaVersion,
		PackageID:      packageID,
		TenantID:       request.TenantID,
		Purpose:        request.Purpose,
		CreatedAt:      createdAt,
		Producer:       s.producer,
		Role:           request.Role,
		Resources:      cloneResourceSlice(resources),
		MemoryScopes:   cloneScopeSlice(scopes),
		FieldCatalog:   fieldCatalog(resources),
		ExcludedFields: excludedFieldCatalog(),
		Files:          fileMeta,
		Counts:         counts,
	}
	manifestPayload, err := marshalIndented(manifest)
	if err != nil {
		return nil, err
	}
	files["manifest.json"] = manifestPayload

	archive, err := makeArchive(files, createdAt)
	if err != nil {
		return nil, err
	}
	artifact := &ExportArtifact{
		ID:        packageID,
		Manifest:  manifest,
		Files:     files,
		Archive:   archive,
		CreatedAt: createdAt,
	}
	s.store.PutArtifact(artifact)
	return cloneArtifact(artifact), nil
}

func (s *Service) GetExport(id string) (*ExportArtifact, error) {
	artifact, ok := s.store.GetArtifact(id)
	if !ok {
		return nil, apiError("export_not_found", "export package not found", 404)
	}
	return artifact, nil
}

func appendVersionedTombstoneFiles(files map[string][]byte, meta []PackageFile, tombstones []Tombstone, request ExportRequest) []PackageFile {
	grouped := make(map[uint64][]Tombstone)
	for _, tombstone := range tombstones {
		grouped[tombstone.Version] = append(grouped[tombstone.Version], tombstone)
	}
	versions := make([]uint64, 0, len(grouped))
	for version := range grouped {
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i] < versions[j] })
	for _, version := range versions {
		records := grouped[version]
		sort.Slice(records, func(i, j int) bool { return records[i].MemoryID < records[j].MemoryID })
		filePath := fmt.Sprintf("snapshots/tombstones/tombstones-v%06d.json", version)
		payload, err := marshalIndented(ExportFile[Tombstone]{
			SchemaVersion: exportSchemaVersion + "/tombstone",
			TenantID:      request.TenantID,
			Purpose:       "deletion-safety",
			Version:       version,
			Records:       records,
		})
		if err != nil {
			continue
		}
		files[filePath] = payload
		meta = append(meta, PackageFile{Path: filePath, SHA256: digestBytes(payload), Records: len(records), Version: version})
	}
	return meta
}

func appendVersionedAuthorizationFiles(files map[string][]byte, meta []PackageFile, grants []AuthorizationGrant, request ExportRequest) []PackageFile {
	grouped := make(map[uint64][]AuthorizationGrant)
	for _, grant := range grants {
		grouped[grant.Version] = append(grouped[grant.Version], grant)
	}
	versions := make([]uint64, 0, len(grouped))
	for version := range grouped {
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i] < versions[j] })
	for _, version := range versions {
		records := grouped[version]
		sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
		filePath := fmt.Sprintf("snapshots/authorizations/authorizations-v%06d.json", version)
		payload, err := marshalIndented(ExportFile[AuthorizationGrant]{
			SchemaVersion: exportSchemaVersion + "/authorization",
			TenantID:      request.TenantID,
			Purpose:       request.Purpose,
			Version:       version,
			Records:       records,
		})
		if err != nil {
			continue
		}
		files[filePath] = payload
		meta = append(meta, PackageFile{Path: filePath, SHA256: digestBytes(payload), Records: len(records), Version: version})
	}
	return meta
}

func marshalIndented(value any) ([]byte, error) {
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(payload, '\n'), nil
}

func makeArchive(files map[string][]byte, modified time.Time) ([]byte, error) {
	paths := make([]string, 0, len(files))
	for filePath := range files {
		paths = append(paths, filePath)
	}
	sort.Strings(paths)
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, filePath := range paths {
		header := &zip.FileHeader{Name: path.Clean(filePath), Method: zip.Deflate, Modified: modified}
		header.SetMode(0o600)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			writer.Close()
			return nil, err
		}
		if _, err := entry.Write(files[filePath]); err != nil {
			writer.Close()
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func containsResource(resources []ResourceKind, wanted ResourceKind) bool {
	for _, resource := range resources {
		if resource == wanted {
			return true
		}
	}
	return false
}
