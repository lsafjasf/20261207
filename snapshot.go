package main

import "sort"

type ActionResult struct {
	Candidate  Candidate      `json:"candidate"`
	Memory     *Memory        `json:"memory,omitempty"`
	Snapshot   SnapshotRecord `json:"snapshot"`
	APIVersion string         `json:"apiVersion"`
}

func (s *Service) writeSnapshotLocked(actor Actor, apiVersion, kind string, scope map[string]any, items []any, metadata map[string]any) (SnapshotRecord, error) {
	snapshotID := s.store.NextID("snap")
	file := SnapshotFile{
		Schema:           "prefgate.snapshot/v1",
		Service:          ServiceName,
		APIVersion:       apiVersion,
		SnapshotID:       snapshotID,
		Kind:             kind,
		CreatedAt:        s.Now(),
		Principal:        actor,
		PermissionScoped: true,
		Redacted:         !actor.Can(PermissionSourceDetail),
		Scope:            scope,
		Items:            items,
		Metadata:         metadata,
	}
	record, err := s.store.WriteSnapshotFile(file)
	if err != nil {
		return SnapshotRecord{}, err
	}
	s.store.Data().Snapshots = append(s.store.Data().Snapshots, record)
	return record, nil
}

func (s *Service) ListSnapshots() []SnapshotRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := append([]SnapshotRecord(nil), s.store.Data().Snapshots...)
	sort.Slice(records, func(i, j int) bool { return records[i].At.After(records[j].At) })
	return records
}

func (s *Service) GetSnapshot(id string) (SnapshotRecord, SnapshotFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, record := range s.store.Data().Snapshots {
		if record.ID == id {
			file, err := s.store.ReadSnapshot(record)
			if err != nil {
				return SnapshotRecord{}, SnapshotFile{}, NewAPIError(500, "snapshot_read_failed", "snapshot file is unavailable", map[string]any{"path": record.Path})
			}
			return record, file, nil
		}
	}
	return SnapshotRecord{}, SnapshotFile{}, NewAPIError(404, "snapshot_not_found", "snapshot does not exist", map[string]any{"snapshotId": id})
}

func (s *Service) ListFailures(actor Actor, projectID, reason string) []FailureRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []FailureRecord
	for _, record := range s.store.Data().Failures {
		if projectID != "" && record.ProjectID != projectID {
			continue
		}
		if reason != "" && record.Code != reason {
			continue
		}
		result = append(result, record)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].At.After(result[j].At) })
	return result
}

func (s *Service) ListAudit(actor Actor) []AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	events := append([]AuditEvent(nil), s.store.Data().Audit...)
	sort.Slice(events, func(i, j int) bool { return events[i].At.After(events[j].At) })
	return events
}
