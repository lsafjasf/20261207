package memoryexport

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func (s *Service) Import(request ImportRequest) (*ImportJob, error) {
	if err := validateIdentity(request.TenantID, request.ActorID, request.Role); err != nil {
		return nil, err
	}
	if err := validatePurpose(request.Purpose); err != nil {
		return nil, err
	}
	if !canImport(request.Role) {
		return nil, apiError("import_forbidden", "only owner and admin roles may import packages", 403)
	}
	resources, err := allowedImportResources(request.Role, request.Resources)
	if err != nil {
		return nil, err
	}
	scopes, err := allowedImportScopes(request.Role, request.MemoryScopes)
	if err != nil {
		return nil, err
	}
	job := &ImportJob{
		ID:              newID("imp"),
		TenantID:        request.TenantID,
		ActorID:         request.ActorID,
		Role:            request.Role,
		Purpose:         request.Purpose,
		Status:          ImportStatusProcessing,
		ProcessingState: ProcessingRunning,
		Resources:       cloneResourceSlice(resources),
		MemoryScopes:    cloneScopeSlice(scopes),
		CreatedAt:       s.now().UTC(),
		Failures:        make([]ImportFailure, 0),
	}
	s.store.CreateJob(job)

	parsed, err := readPackage(request.PackageBytes)
	if err != nil {
		s.addFailure(job, "package", "package", "", errorCode(err, "package_invalid"), err.Error(), "")
		s.finishJob(job)
		return s.store.UpdateJob(job), err
	}
	job.PackageID = parsed.Manifest.PackageID
	if parsed.Manifest.TenantID != request.TenantID {
		err := apiError("tenant_mismatch", "package tenant does not match import tenant", 403)
		s.addFailure(job, "package", "manifest", "", err.Code, err.Message, "manifest.json")
		s.finishJob(job)
		return s.store.UpdateJob(job), err
	}
	if parsed.Manifest.Purpose != request.Purpose {
		err := apiError("purpose_mismatch", "package purpose does not match import purpose", 403)
		s.addFailure(job, "package", "manifest", "", err.Code, err.Message, "manifest.json")
		s.finishJob(job)
		return s.store.UpdateJob(job), err
	}

	filePaths := make([]string, 0, len(parsed.Manifest.Files))
	for _, file := range parsed.Manifest.Files {
		filePaths = append(filePaths, file.Path)
	}
	sort.Strings(filePaths)

	// Deletion safety is applied first and independent of requested data scope.
	for _, filePath := range filePaths {
		if !isTombstonePath(filePath) {
			continue
		}
		s.importTombstoneFile(job, request, parsed, filePath)
	}
	for _, filePath := range filePaths {
		if !isAuthorizationPath(filePath) {
			continue
		}
		s.importAuthorizationFile(job, request, parsed, filePath)
	}
	for _, filePath := range filePaths {
		if !isValidationPath(filePath) {
			continue
		}
		s.importValidationFile(job, request, parsed, filePath)
	}
	for _, filePath := range filePaths {
		if !isMemoryPath(filePath) {
			continue
		}
		s.importMemoryFile(job, request, parsed, filePath)
	}

	s.finishJob(job)
	return s.store.UpdateJob(job), nil
}

func (s *Service) GetImport(id string) (*ImportJob, error) {
	job, ok := s.store.GetJob(id)
	if !ok {
		return nil, apiError("import_not_found", "import job not found", 404)
	}
	return job, nil
}

func (s *Service) importTombstoneFile(job *ImportJob, request ImportRequest, parsed *parsedPackage, filePath string) {
	file, err := decodeFile[Tombstone](parsed.Files[filePath])
	if err != nil {
		s.addFailure(job, "parse", "tombstone", "", errorCode(err, "package_json_invalid"), err.Error(), filePath)
		return
	}
	if file.TenantID != request.TenantID {
		s.addFailure(job, "validate", "tombstone", "", "tenant_mismatch", "tombstone snapshot tenant does not match import tenant", filePath)
		return
	}
	for i, tombstone := range file.Records {
		if tombstone.TenantID != request.TenantID || tombstone.MemoryID == "" {
			s.addFailure(job, "validate", "tombstone", tombstone.MemoryID, "tombstone_invalid", "tombstone tenant or memory_id is invalid", filePath)
			continue
		}
		if tombstone.Version == 0 {
			tombstone.Version = file.Version
		}
		if tombstone.Version == 0 {
			s.addFailure(job, "validate", "tombstone", tombstone.MemoryID, "tombstone_version_missing", "tombstone has no version", filePath)
			continue
		}
		if tombstone.Source == "" {
			tombstone.Source = fmt.Sprintf("%s#%d", filePath, i)
		}
		if _, err := s.store.AddTombstone(tombstone); err != nil {
			s.addFailure(job, "apply", "tombstone", tombstone.MemoryID, errorCode(err, "tombstone_invalid"), err.Error(), filePath)
			continue
		}
		job.Counts.Tombstones++
	}
}

func (s *Service) importMemoryFile(job *ImportJob, request ImportRequest, parsed *parsedPackage, filePath string) {
	if !containsResource(job.Resources, ResourceMemories) {
		s.addFailure(job, "scope", "memory", "", "resource_not_allowed", "memories are outside the requested import resources", filePath)
		return
	}
	file, err := decodeFile[MemoryExport](parsed.Files[filePath])
	if err != nil {
		s.addFailure(job, "parse", "memory", "", errorCode(err, "package_json_invalid"), err.Error(), filePath)
		return
	}
	if file.TenantID != request.TenantID || file.Purpose != request.Purpose {
		s.addFailure(job, "validate", "memory", "", "file_scope_mismatch", "memory file tenant or purpose does not match import request", filePath)
		return
	}
	for i := range file.Records {
		record := sanitizedMemoryExport(file.Records[i])
		if record.TenantID != request.TenantID || record.Purpose != request.Purpose {
			s.addFailure(job, "validate", "memory", record.ID, "record_scope_mismatch", "memory tenant or purpose does not match import request", filePath)
			continue
		}
		if !containsScope(job.MemoryScopes, record.Scope) {
			s.addFailure(job, "scope", "memory", record.ID, "memory_scope_not_allowed", "memory scope is outside the requested import scope", filePath)
			continue
		}
		if deleted, tombstone := s.store.IsTombstoned(request.TenantID, record.ID); deleted {
			s.addFailure(job, "tombstone", "memory", record.ID, "tombstone_wins",
				fmt.Sprintf("deletion tombstone version %d remains effective", tombstone.Version), filePath)
			continue
		}
		current, exists := s.store.GetMemory(request.TenantID, record.ID)
		if !exists {
			memory := Memory{
				ID:        record.ID,
				TenantID:  record.TenantID,
				OwnerID:   record.OwnerID,
				Scope:     record.Scope,
				Kind:      record.Kind,
				Title:     record.Title,
				Content:   record.Content,
				Purposes:  []string{request.Purpose},
				Version:   record.Version,
				UpdatedAt: record.UpdatedAt,
			}
			if _, err := s.store.AddMemory(memory); err != nil {
				s.addFailure(job, "apply", "memory", record.ID, errorCode(err, "memory_invalid"), err.Error(), filePath)
				continue
			}
			job.Counts.Restored++
			continue
		}
		currentView := memoryExportView(current, request.Purpose)
		if digestValue(currentView) == digestValue(record) {
			job.Counts.Skipped++
			continue
		}
		s.recordConflict(job, request, "memory", record.ID, filePath, currentView, record)
	}
}

func (s *Service) importValidationFile(job *ImportJob, request ImportRequest, parsed *parsedPackage, filePath string) {
	if !containsResource(job.Resources, ResourceValidationRuns) {
		s.addFailure(job, "scope", "validation_run", "", "resource_not_allowed", "validation runs are outside the requested import resources", filePath)
		return
	}
	file, err := decodeFile[ValidationRunExport](parsed.Files[filePath])
	if err != nil {
		s.addFailure(job, "parse", "validation_run", "", errorCode(err, "package_json_invalid"), err.Error(), filePath)
		return
	}
	if file.TenantID != request.TenantID || file.Purpose != request.Purpose {
		s.addFailure(job, "validate", "validation_run", "", "file_scope_mismatch", "validation file tenant or purpose does not match import request", filePath)
		return
	}
	for i := range file.Records {
		record := sanitizedValidationExport(file.Records[i])
		if record.TenantID != request.TenantID || record.Purpose != request.Purpose {
			s.addFailure(job, "validate", "validation_run", record.ID, "record_scope_mismatch", "validation tenant or purpose does not match import request", filePath)
			continue
		}
		if !containsScope(job.MemoryScopes, record.Scope) {
			s.addFailure(job, "scope", "validation_run", record.ID, "memory_scope_not_allowed", "validation scope is outside the requested import scope", filePath)
			continue
		}
		current, exists := s.store.GetValidationRun(request.TenantID, record.ID)
		if !exists {
			run := ValidationRun{
				ID:              record.ID,
				TenantID:        record.TenantID,
				OwnerID:         record.OwnerID,
				Scope:           record.Scope,
				Check:           record.Check,
				Status:          record.Status,
				ExecutionResult: redactMap(record.ExecutionResult),
				Purposes:        []string{request.Purpose},
				Version:         record.Version,
				ExecutedAt:      record.ExecutedAt,
			}
			if _, err := s.store.AddValidationRun(run); err != nil {
				s.addFailure(job, "apply", "validation_run", record.ID, errorCode(err, "validation_invalid"), err.Error(), filePath)
				continue
			}
			job.Counts.Restored++
			continue
		}
		currentView := validationExportView(current, request.Purpose)
		if digestValue(currentView) == digestValue(record) {
			job.Counts.Skipped++
			continue
		}
		s.recordConflict(job, request, "validation_run", record.ID, filePath, currentView, record)
	}
}

func (s *Service) importAuthorizationFile(job *ImportJob, request ImportRequest, parsed *parsedPackage, filePath string) {
	if !containsResource(job.Resources, ResourceAuthorizations) {
		s.addFailure(job, "scope", "authorization", "", "resource_not_allowed", "authorizations are outside the requested import resources", filePath)
		return
	}
	file, err := decodeFile[AuthorizationGrant](parsed.Files[filePath])
	if err != nil {
		s.addFailure(job, "parse", "authorization", "", errorCode(err, "package_json_invalid"), err.Error(), filePath)
		return
	}
	if file.TenantID != request.TenantID || file.Purpose != request.Purpose {
		s.addFailure(job, "validate", "authorization", "", "file_scope_mismatch", "authorization file tenant or purpose does not match import request", filePath)
		return
	}
	for i := range file.Records {
		record := &file.Records[i]
		if record.TenantID != request.TenantID || !containsPurpose(record.Purposes, request.Purpose) {
			s.addFailure(job, "validate", "authorization", record.ID, "record_scope_mismatch", "authorization tenant or purpose does not match import request", filePath)
			continue
		}
		if !allScopesAllowed(job.MemoryScopes, record.MemoryScopes) {
			s.addFailure(job, "scope", "authorization", record.ID, "memory_scope_not_allowed", "authorization grants a scope outside the requested import scope", filePath)
			continue
		}
		if record.Version == 0 {
			record.Version = file.Version
		}
		if record.Version == 0 {
			s.addFailure(job, "validate", "authorization", record.ID, "version_missing", "authorization has no version", filePath)
			continue
		}
		if _, exists := s.store.GetAuthorizationGrantVersion(request.TenantID, record.ID, record.Version); exists {
			current, _ := s.store.GetAuthorizationGrantVersion(request.TenantID, record.ID, record.Version)
			if digestValue(current) == digestValue(record) {
				job.Counts.Skipped++
				continue
			}
			s.recordConflict(job, request, "authorization", record.ID, filePath, current, record)
			continue
		}
		if _, err := s.store.AddAuthorizationGrant(*record); err != nil {
			s.addFailure(job, "apply", "authorization", record.ID, errorCode(err, "authorization_invalid"), err.Error(), filePath)
			continue
		}
		job.Counts.Restored++
	}
}

func (s *Service) addFailure(job *ImportJob, stage, entityType, entityID, code, message, source string) {
	job.Failures = append(job.Failures, ImportFailure{
		Stage:      stage,
		EntityType: entityType,
		EntityID:   entityID,
		Code:       code,
		Message:    message,
		Source:     source,
		RecordedAt: s.now().UTC(),
	})
	job.Counts.Failures = len(job.Failures)
}

func (s *Service) finishJob(job *ImportJob) {
	job.Counts.Failures = len(job.Failures)
	job.Counts.Conflicts = len(job.ConflictIDs)
	now := s.now().UTC()
	switch {
	case len(job.ConflictIDs) > 0:
		job.Status = ImportStatusPendingReview
		job.ProcessingState = ProcessingAwaitingReview
	case len(job.Failures) > 0 && job.Counts.Restored == 0:
		job.Status = ImportStatusFailed
		job.ProcessingState = ProcessingFailed
		job.CompletedAt = &now
	case len(job.Failures) > 0:
		job.Status = ImportStatusPartial
		job.ProcessingState = ProcessingCompleted
		job.CompletedAt = &now
	default:
		job.Status = ImportStatusCompleted
		job.ProcessingState = ProcessingCompleted
		job.CompletedAt = &now
	}
}

func (s *Service) recordConflict(job *ImportJob, request ImportRequest, entityType, entityID, filePath string, current, incoming any) {
	currentPayload, err := json.Marshal(current)
	if err != nil {
		s.addFailure(job, "conflict", entityType, entityID, "payload_encode_failed", err.Error(), filePath)
		return
	}
	incomingPayload, err := json.Marshal(incoming)
	if err != nil {
		s.addFailure(job, "conflict", entityType, entityID, "payload_encode_failed", err.Error(), filePath)
		return
	}
	now := s.now().UTC()
	conflict := &Conflict{
		ID:               newID("cf"),
		ImportID:         job.ID,
		TenantID:         request.TenantID,
		EntityType:       entityType,
		EntityID:         entityID,
		Status:           "pending_review",
		ProcessingStatus: "awaiting_review",
		ResolutionStatus: "unresolved",
		Current: ConflictSource{
			Side:       "current",
			Source:     fmt.Sprintf("tenant-store/%s/%s", request.TenantID, entityID),
			TenantID:   request.TenantID,
			Version:    payloadVersion(current),
			SHA256:     digestBytes(currentPayload),
			Payload:    append(json.RawMessage(nil), currentPayload...),
			ObservedAt: now,
		},
		Incoming: ConflictSource{
			Side:       "incoming",
			Source:     fmt.Sprintf("package/%s/%s", job.PackageID, filePath),
			TenantID:   request.TenantID,
			Version:    payloadVersion(incoming),
			SHA256:     digestBytes(incomingPayload),
			Payload:    append(json.RawMessage(nil), incomingPayload...),
			ObservedAt: now,
		},
		CreatedAt: now,
	}
	s.store.AddConflict(conflict)
	job.ConflictIDs = append(job.ConflictIDs, conflict.ID)
}

func payloadVersion(value any) uint64 {
	switch typed := value.(type) {
	case MemoryExport:
		return typed.Version
	case ValidationRunExport:
		return typed.Version
	case AuthorizationGrant:
		return typed.Version
	case *MemoryExport:
		return typed.Version
	case *ValidationRunExport:
		return typed.Version
	case *AuthorizationGrant:
		return typed.Version
	default:
		return 0
	}
}

func memoryExportView(memory Memory, purpose string) MemoryExport {
	content := redactText(memory.Content)
	return MemoryExport{
		ID:            memory.ID,
		TenantID:      memory.TenantID,
		OwnerID:       memory.OwnerID,
		Scope:         memory.Scope,
		Kind:          memory.Kind,
		Title:         redactText(memory.Title),
		Content:       content,
		ContentSHA256: digestBytes([]byte(content)),
		Purpose:       purpose,
		Version:       memory.Version,
		UpdatedAt:     memory.UpdatedAt.UTC(),
	}
}

func sanitizedMemoryExport(record MemoryExport) MemoryExport {
	record.Title = redactText(record.Title)
	record.Content = redactText(record.Content)
	record.ContentSHA256 = digestBytes([]byte(record.Content))
	return record
}

func sanitizedValidationExport(record ValidationRunExport) ValidationRunExport {
	record.ExecutionResult = redactMap(record.ExecutionResult)
	record.ResultPreview = redactedPreview(record.ExecutionResult, 512)
	record.ResultSHA256 = digestValue(record.ExecutionResult)
	return record
}

func validationExportView(run ValidationRun, purpose string) ValidationRunExport {
	redacted := redactMap(run.ExecutionResult)
	return ValidationRunExport{
		ID:              run.ID,
		TenantID:        run.TenantID,
		OwnerID:         run.OwnerID,
		Scope:           run.Scope,
		Check:           run.Check,
		Status:          run.Status,
		ExecutionResult: redacted,
		ResultPreview:   redactedPreview(redacted, 512),
		ResultSHA256:    digestValue(redacted),
		Purpose:         purpose,
		Version:         run.Version,
		ExecutedAt:      run.ExecutedAt.UTC(),
	}
}

func containsScope(scopes []Scope, scope Scope) bool {
	for _, candidate := range scopes {
		if candidate == scope {
			return true
		}
	}
	return false
}

func allScopesAllowed(allowed, requested []Scope) bool {
	for _, scope := range requested {
		if !containsScope(allowed, scope) {
			return false
		}
	}
	return true
}

func isTombstonePath(filePath string) bool {
	return strings.HasPrefix(filePath, "snapshots/tombstones/")
}

func isAuthorizationPath(filePath string) bool {
	return strings.HasPrefix(filePath, "snapshots/authorizations/")
}

func isValidationPath(filePath string) bool {
	return filePath == "validation_runs.json"
}

func isMemoryPath(filePath string) bool {
	return filePath == "memories.json"
}

func errorCode(err error, fallback string) string {
	if typed, ok := err.(*APIError); ok && typed.Code != "" {
		return typed.Code
	}
	return fallback
}
