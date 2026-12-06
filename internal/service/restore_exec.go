package service

import (
	"fmt"
	"path/filepath"

	"memoryd/internal/model"
	"memoryd/internal/store"
)

func (s *Service) ExecuteRestore(req model.RestoreRequest) (*model.RestoreResult, error) {
	if req.Operator == "" {
		return nil, errValidation("operator is required")
	}
	if req.BackupID == "" {
		return nil, errValidation("backup_id is required")
	}
	var result *model.RestoreResult
	err := s.store.Update(func(st *model.State) error {
		backup := st.Backups[req.BackupID]
		if backup == nil {
			return errNotFound("backup %s", req.BackupID)
		}
		if req.PlanID != "" {
			existing := st.Plans[req.PlanID]
			if existing == nil {
				return errNotFound("restore plan %s", req.PlanID)
			}
			if existing.BackupID != backup.ID {
				return errValidation("restore plan %s belongs to backup %s", req.PlanID, existing.BackupID)
			}
		}
		version := st.AdvanceVersion()
		now := s.clock()
		before := stateHash(st)
		plan := s.buildRestorePlan(st, backup, req, version, now)
		plan.ID = fmt.Sprintf("plan-%06d", version)
		st.Plans[plan.ID] = plan

		backupMemories := map[string]model.Memory{}
		for _, memory := range backup.Memories {
			backupMemories[memory.ID] = memory
		}
		backupRefs := map[string]model.DerivedReference{}
		for _, ref := range backup.References {
			backupRefs[ref.ID] = ref
		}
		backupTasks := map[string]model.Task{}
		for _, task := range backup.Tasks {
			backupTasks[task.ID] = task
		}
		expired := map[string]model.ExpiredSummary{}
		for _, summary := range plan.Expired {
			expired[summary.ID] = summary
		}
		receipt := s.startReceipt(st, version, "restore", req.Operator, model.PurgeScope{})
		receipt.BackupID = backup.ID
		record := &model.RestoreRecord{
			ID: fmt.Sprintf("restore-%06d", version), PlanID: plan.ID, Version: version,
			BackupID: backup.ID, Operator: req.Operator, Diff: plan.Diff,
			Status: model.ReceiptSucceeded, CreatedAt: now,
			ReconfirmationRequired: append([]string(nil), plan.Diff.TasksNeedingReconfirmation...),
		}
		blockedTombstones := map[string]bool{}

		for _, item := range plan.Items {
			switch item.Kind {
			case "memory":
				if item.Action == "blocked" {
					if tomb := st.Tombstones[item.MemoryID]; tomb != nil {
						blockedTombstones[tomb.ID] = true
						addUnique(&tomb.SupersededBackups, backup.ID)
					}
					continue
				}
				if item.Action != "add" && item.Action != "update" && item.Action != "restore_expired_summary" {
					continue
				}
				source, ok := backupMemories[item.ID]
				if !ok {
					continue
				}
				if st.Tombstones[item.ID] != nil {
					continue
				}
				memory := source
				memory.Status = model.MemoryActive
				memory.DeletedAt = nil
				memory.UpdatedAt = now
				if existing := st.Memories[item.ID]; existing != nil {
					memory.CreatedAt = existing.CreatedAt
				}
				if memory.CreatedAt.IsZero() {
					memory.CreatedAt = now
				}
				if item.Action == "restore_expired_summary" {
					if mockSummary, ok := expired[item.ID]; ok {
						memory.Content = mockSummary.Content
						memory.ContentSource = mockSummary.Source
						memory.Expired = true
						memory.ExpiredAt = &mockSummary.ExpiredAt
						memory.UpdatedAt = now
					}
				}
				receipt.MemoryIDs = append(receipt.MemoryIDs, item.ID)
				record.RestoredMemoryIDs = append(record.RestoredMemoryIDs, item.ID)
				clone := memory
				st.Memories[item.ID] = &clone
			case "reference":
				if item.Action == "blocked" {
					if item.BlockedAt != nil {
						if tomb := st.Tombstones[item.BlockedAt.MemoryID]; tomb != nil {
							blockedTombstones[tomb.ID] = true
							addUnique(&tomb.SupersededBackups, backup.ID)
						}
					}
					continue
				}
				if item.Action != "add" && item.Action != "unchanged" {
					continue
				}
				ref, ok := backupRefs[item.ID]
				if !ok {
					continue
				}
				if st.Tombstones[ref.SourceMemoryID] != nil || st.Tombstones[ref.DerivedMemoryID] != nil {
					continue
				}
				if st.Memories[ref.SourceMemoryID] == nil {
					continue
				}
				if ref.DerivedMemoryID != "" && st.Memories[ref.DerivedMemoryID] == nil {
					continue
				}
				ref.Status = model.RefActive
				keepLock := ref.LockedByTask != "" && !contains(req.ConfirmedTasks, ref.LockedByTask)
				if keepLock {
					if backupTask, ok := backupTasks[ref.LockedByTask]; ok && backupTask.Status != model.TaskRunning {
						keepLock = false
					}
					if current := st.Tasks[ref.LockedByTask]; current != nil && current.Status == model.TaskAwaiting {
						keepLock = true
					}
				}
				if !keepLock {
					ref.LockedByTask = ""
				}
				ref.UpdatedAt = now
				if ref.CreatedAt.IsZero() {
					ref.CreatedAt = now
				}
				clone := ref
				st.References[item.ID] = &clone
				record.RestoredReferenceIDs = append(record.RestoredReferenceIDs, item.ID)
			case "task":
				switch item.Action {
				case "awaiting_reconfirmation", "confirmed_running", "restore":
					source, ok := backupTasks[item.ID]
					if !ok {
						continue
					}
					task := source
					task.SourceBackupID = backup.ID
					task.UpdatedAt = now
					if item.Action == "awaiting_reconfirmation" {
						task.Status = model.TaskAwaiting
						task.ConfirmedBy = ""
						task.ConfirmedAt = nil
					} else if item.Action == "confirmed_running" {
						task.Status = model.TaskRunning
						task.ConfirmedBy = req.Operator
						task.ConfirmedAt = &now
					}
					clone := task
					st.Tasks[item.ID] = &clone
					record.RestoredTaskIDs = append(record.RestoredTaskIDs, item.ID)
				}
			}
		}

		for _, tomb := range st.Tombstones {
			if blockedTombstones[tomb.ID] {
				receipt.TombstoneIDs = append(receipt.TombstoneIDs, tomb.ID)
			}
		}
		receipt.Blocks = planBlocks(plan)
		if plan.BlockedAt != nil {
			receipt.BlockedAt = plan.BlockedAt
			record.BlockedAt = plan.BlockedAt
		}
		switch {
		case len(plan.Diff.BlockedByTombstone) > 0 && len(record.RestoredMemoryIDs)+len(record.RestoredTaskIDs) == 0:
			receipt.Status = model.ReceiptBlocked
			receipt.ProcessingStatus = "rejected_by_tombstone"
			record.Status = model.ReceiptBlocked
		case len(plan.Diff.BlockedByTombstone) > 0:
			receipt.Status = model.ReceiptPartial
			receipt.ProcessingStatus = "committed_with_blocks"
			record.Status = model.ReceiptPartial
		default:
			receipt.Status = model.ReceiptSucceeded
			receipt.ProcessingStatus = "committed"
			record.Status = model.ReceiptSucceeded
		}
		receipt.Detail = fmt.Sprintf("restore evaluated %d backup memories; %d blocked by tombstones",
			len(backup.Memories), len(plan.Diff.BlockedByTombstone))
		record.ReceiptID = receipt.ID
		st.AddReceipt(receipt)

		snapshot := s.appendHistory(st, model.HistorySnapshot{
			Kind: "restore", Version: version, Operator: req.Operator,
			TombstoneIDs: append([]string(nil), receipt.TombstoneIDs...),
			Diff:         &plan.Diff, Status: record.Status, BeforeHash: before,
			AfterHash: stateHash(st), RestoreID: record.ID, CreatedAt: now,
		})
		record.SnapshotID = snapshot.ID
		if err := store.WriteJSONAtomic(filepath.Join(s.store.HistoryDir(), snapshot.ID+".json"), snapshot); err != nil {
			return err
		}
		st.Restores[record.ID] = record
		result = &model.RestoreResult{Plan: plan, Record: record, Receipt: receipt, SnapshotID: snapshot.ID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func addUnique(values *[]string, value string) {
	for _, existing := range *values {
		if existing == value {
			return
		}
	}
	*values = append(*values, value)
}

func (s *Service) GetPlan(id string) (*model.RestorePlan, error) {
	var out *model.RestorePlan
	s.store.View(func(st *model.State) {
		if plan := st.Plans[id]; plan != nil {
			copy := *plan
			out = &copy
		}
	})
	if out == nil {
		return nil, errNotFound("restore plan %s", id)
	}
	return out, nil
}

func (s *Service) ListMockSummaries() []*model.ExpiredSummary {
	var out []*model.ExpiredSummary
	s.store.View(func(st *model.State) {
		for _, summary := range st.MockSummaries {
			copy := *summary
			out = append(out, &copy)
		}
	})
	return out
}
