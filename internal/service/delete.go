package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"memoryd/internal/model"
	"memoryd/internal/store"
)

func (s *Service) DeleteMemory(memoryID string, req model.DeleteRequest) (*model.DeleteResult, error) {
	if req.Operator == "" {
		return nil, errValidation("operator is required")
	}
	if req.Reason == "" {
		req.Reason = "user requested deletion"
	}
	var result *model.DeleteResult
	err := s.store.Update(func(st *model.State) error {
		root := st.Memories[memoryID]
		if root == nil {
			return errNotFound("memory %s", memoryID)
		}
		if root.Status == model.MemoryDeleted {
			return errConflict("memory %s is already deleted", memoryID)
		}
		objectivity := stateHash(st)
		now := s.clock()
		version := st.AdvanceVersion()
		deletedIDs, refIDs := collectCascade(st, memoryID)
		scope := req.Scope
		if len(scope.MemoryIDs) == 0 && len(scope.SessionIDs) == 0 && len(scope.PackageIDs) == 0 && !scope.All {
			scope.MemoryIDs = append([]string(nil), deletedIDs...)
			scope.IncludeDerived = true
		}
		receipt := s.startReceipt(st, version, "delete", req.Operator, scope)
		receipt.MemoryIDs = append([]string(nil), deletedIDs...)

		rootTombstoneID := fmt.Sprintf("tomb-%06d", version)
		firstTombstoneID := ""
		for i, id := range deletedIDs {
			memory := st.Memories[id]
			deletedAt := now
			memory.Status = model.MemoryDeleted
			memory.DeletedAt = &deletedAt
			memory.UpdatedAt = now
			originKeys := []string{memory.OriginKey}
			if memory.OriginKey == "" {
				originKeys = []string{originKey(memory.Kind, memory.Content)}
			}
			tombID := rootTombstoneID
			if i > 0 {
				tombID = fmt.Sprintf("%s-derived-%d", rootTombstoneID, i)
			} else {
				firstTombstoneID = tombID
			}
			tomb := &model.Tombstone{
				ID: tombID, MemoryID: id, DeletedMemoryVersion: memory.Version,
				OriginKeys: originKeys, Scope: scope, Operator: req.Operator,
				Reason: req.Reason, DeletedAt: now, RootTombstoneID: rootTombstoneID,
				Cascade: i > 0, ReceiptID: receipt.ID, ReferenceIDs: append([]string(nil), refIDs...),
			}
			if i == 0 {
				tomb.RootTombstoneID = ""
			}
			st.Tombstones[id] = tomb
			receipt.TombstoneIDs = append(receipt.TombstoneIDs, tomb.ID)
		}
		_ = firstTombstoneID

		sort.Strings(refIDs)
		purgeTargets := make([]model.PurgeTarget, 0, len(deletedIDs)+len(refIDs))
		for _, id := range deletedIDs {
			memory := st.Memories[id]
			if !scopeCoversMemory(scope, memory) {
				continue
			}
			purgeTargets = append(purgeTargets, model.PurgeTarget{
				ID: id, Kind: "memory", MemoryID: id, Status: model.MemoryDeleted,
			})
		}
		for _, id := range refIDs {
			ref := st.References[id]
			ref.Status = model.RefOrphaned
			ref.BlockedByTombstoneID = rootTombstoneID
			ref.UpdatedAt = now
			source := st.Memories[ref.SourceMemoryID]
			derived := st.Memories[ref.DerivedMemoryID]
			if !scopeCoversMemory(scope, source) && !scopeCoversMemory(scope, derived) {
				continue
			}
			purgeTargets = append(purgeTargets, model.PurgeTarget{
				ID: id, Kind: "derived_reference", MemoryID: ref.SourceMemoryID,
				LockedByTask: ref.LockedByTask, Status: model.RefOrphaned,
			})
		}
		purgeID := fmt.Sprintf("purge-%06d", version)
		batch := &model.PurgeBatch{
			ID: purgeID, Scope: scope, Operator: req.Operator,
			TombstoneIDs: append([]string(nil), receipt.TombstoneIDs...),
			Targets:      purgeTargets, Status: model.PurgePending, ReceiptID: receipt.ID,
			CreatedAt: now, UpdatedAt: now,
		}
		st.Purges[purgeID] = batch
		receipt.PurgeID = purgeID

		attempt, failures := evaluatePurge(st, batch, version, 1, now)
		batch.Attempts = append(batch.Attempts, attempt)
		batch.Failures = failures
		batch.Status = model.PurgeComplete
		if len(failures) > 0 {
			batch.Status = model.PurgeFailed
		}
		batch.UpdatedAt = now
		delivery, err := s.writePurgeDelivery(st, batch, attempt, failures, req.Operator)
		if err != nil {
			return err
		}
		batch.Deliveries = append(batch.Deliveries, *delivery)
		batch.LatestDelivery = delivery
		receipt.DeliveryPath = delivery.Path

		if len(failures) > 0 {
			receipt.Status = model.ReceiptFailed
			receipt.ProcessingStatus = "retry_required"
			blocked := purgeBlockedLocation(st, failures[0])
			receipt.BlockedAt = blocked
			receipt.Blocks = append(receipt.Blocks, *blocked)
			receipt.Detail = "purge delivery is retryable; derived references remain blocked"
		} else {
			receipt.Status = model.ReceiptSucceeded
			receipt.ProcessingStatus = "purged"
		}

		beforeHash := objectivity
		afterHash := stateHash(st)
		snapshot := s.appendHistory(st, model.HistorySnapshot{
			Kind: "delete", Version: version, Operator: req.Operator, Scope: scope,
			TombstoneIDs: append([]string(nil), receipt.TombstoneIDs...),
			Status:       batch.Status, BeforeHash: beforeHash, AfterHash: afterHash,
			CreatedAt: now, RestoreID: "",
		})
		for _, id := range deletedIDs {
			st.Tombstones[id].SnapshotID = snapshot.ID
		}
		if err := store.WriteJSONAtomic(filepath.Join(s.store.HistoryDir(), snapshot.ID+".json"), snapshot); err != nil {
			return err
		}
		st.AddReceipt(receipt)

		result = &model.DeleteResult{
			Receipt: receipt, Purge: batch, SnapshotID: snapshot.ID,
			Derived:    append([]string(nil), deletedIDs[1:]...),
			References: append([]string(nil), refIDs...),
		}
		for _, id := range deletedIDs {
			if tomb := st.Tombstones[id]; tomb != nil {
				copy := *tomb
				result.Tombstones = append(result.Tombstones, copy)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func collectCascade(st *model.State, root string) ([]string, []string) {
	seen := map[string]bool{root: true}
	order := []string{root}
	for i := 0; i < len(order); i++ {
		current := order[i]
		for _, memory := range st.Memories {
			if seen[memory.ID] || memory.Status == model.MemoryDeleted {
				continue
			}
			for _, source := range memory.DerivedFrom {
				if source == current {
					seen[memory.ID] = true
					order = append(order, memory.ID)
					break
				}
			}
		}
	}
	if len(order) > 1 {
		sort.Strings(order[1:])
	}
	deleted := map[string]bool{}
	for _, id := range order {
		deleted[id] = true
	}
	refSet := map[string]bool{}
	for _, ref := range st.References {
		if deleted[ref.SourceMemoryID] || deleted[ref.DerivedMemoryID] {
			refSet[ref.ID] = true
		}
	}
	refIDs := make([]string, 0, len(refSet))
	for id := range refSet {
		refIDs = append(refIDs, id)
	}
	sort.Strings(refIDs)
	return order, refIDs
}

func scopeCoversMemory(scope model.PurgeScope, memory *model.Memory) bool {
	if memory == nil {
		return false
	}
	if scope.All || scope.CoversMemory(memory.ID) {
		return true
	}
	if len(scope.SessionIDs) > 0 && contains(scope.SessionIDs, memory.SessionID) {
		return true
	}
	if len(scope.PackageIDs) > 0 && contains(scope.PackageIDs, memory.PackageID) {
		return true
	}
	return false
}

func evaluatePurge(st *model.State, batch *model.PurgeBatch, version int64, attemptNo int, now time.Time) (model.PurgeAttempt, []model.PurgeFailure) {
	failures := []model.PurgeFailure{}
	errorParts := []string{}
	for _, target := range batch.Targets {
		if target.Kind == "derived_reference" && target.LockedByTask != "" {
			task := st.Tasks[target.LockedByTask]
			locked := task == nil || task.Status == model.TaskRunning
			if locked {
				message := fmt.Sprintf("target %s is locked by running task %s", target.ID, target.LockedByTask)
				errorParts = append(errorParts, message)
				failures = append(failures, model.PurgeFailure{
					TargetID: target.ID, TargetKind: target.Kind, Error: message,
					Attempts: 1, LastAttempt: now,
				})
			}
		}
	}
	attempt := model.PurgeAttempt{
		Attempt: attemptNo, Version: version, At: now, OK: len(failures) == 0,
		Error: strings.Join(errorParts, "; "),
	}
	return attempt, failures
}

func purgeBlockedLocation(st *model.State, failure model.PurgeFailure) *model.BlockedLocation {
	loc := &model.BlockedLocation{
		Kind: failure.TargetKind, ID: failure.TargetID,
		Path:        fmt.Sprintf("purge.targets[%s]", failure.TargetID),
		ReferenceID: failure.TargetID,
		Reason:      "locked_by_task", Detail: failure.Error,
	}
	if ref := st.References[failure.TargetID]; ref != nil {
		loc.ReferenceID = ref.ID
		loc.MemoryID = ref.SourceMemoryID
		loc.TaskID = ref.LockedByTask
	}
	return loc
}

func (s *Service) writePurgeDelivery(st *model.State, batch *model.PurgeBatch, attempt model.PurgeAttempt, failures []model.PurgeFailure, operator string) (*model.PurgeDeliveryRef, error) {
	now := s.clock()
	payload := model.PurgeDelivery{
		Version: attempt.Version, BatchID: batch.ID, ReceiptID: batch.ReceiptID,
		Scope: batch.Scope, Operator: operator, OriginalOperator: batch.Operator,
		TombstoneIDs: append([]string(nil), batch.TombstoneIDs...),
		Attempt:      attempt, Failures: failures, Status: batch.Status, DeliveredAt: now,
	}
	filename := fmt.Sprintf("v%06d-%s.json", attempt.Version, batch.ID)
	path := filepath.Join(s.store.PurgeDir(), filename)
	if err := store.WriteJSONAtomic(path, payload); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	ref := &model.PurgeDeliveryRef{
		Version: attempt.Version, Path: path, Status: batch.Status,
		DeliveredAt: now, SHA256: hex.EncodeToString(sum[:]),
	}
	return ref, nil
}

func (s *Service) RetryPurge(purgeID string, req model.RetryRequest) (*model.PurgeRetryResult, error) {
	if req.Operator == "" {
		return nil, errValidation("operator is required")
	}
	var result *model.PurgeRetryResult
	err := s.store.Update(func(st *model.State) error {
		batch := st.Purges[purgeID]
		if batch == nil {
			return errNotFound("purge %s", purgeID)
		}
		if batch.Status == model.PurgeComplete {
			return errConflict("purge %s is already complete", purgeID)
		}
		now := s.clock()
		version := st.AdvanceVersion()
		receipt := s.startReceipt(st, version, "purge_retry", req.Operator, batch.Scope)
		receipt.PurgeID = batch.ID
		receipt.TombstoneIDs = append([]string(nil), batch.TombstoneIDs...)
		attemptNo := len(batch.Attempts) + 1
		attempt, failures := evaluatePurge(st, batch, version, attemptNo, now)
		for i := range failures {
			failures[i].Attempts = attemptNo
		}
		batch.Attempts = append(batch.Attempts, attempt)
		batch.Failures = failures
		batch.UpdatedAt = now
		batch.Status = model.PurgeComplete
		if len(failures) > 0 {
			batch.Status = model.PurgeFailed
		}
		delivery, err := s.writePurgeDelivery(st, batch, attempt, failures, req.Operator)
		if err != nil {
			return err
		}
		batch.Deliveries = append(batch.Deliveries, *delivery)
		batch.LatestDelivery = delivery
		receipt.DeliveryPath = delivery.Path
		if len(failures) > 0 {
			receipt.Status = model.ReceiptFailed
			receipt.ProcessingStatus = "retry_required"
			receipt.BlockedAt = purgeBlockedLocation(st, failures[0])
			first := *receipt.BlockedAt
			receipt.Blocks = append(receipt.Blocks, first)
			receipt.Detail = "retry still blocked by an active task lease"
		} else {
			receipt.Status = model.ReceiptSucceeded
			receipt.ProcessingStatus = "purged"
			receipt.Detail = "retry delivered; derived references can be removed"
			for _, target := range batch.Targets {
				if target.Kind == "derived_reference" {
					if ref := st.References[target.ID]; ref != nil {
						ref.Status = model.RefPurged
						ref.UpdatedAt = now
					}
				}
			}
		}
		st.AddReceipt(receipt)
		result = &model.PurgeRetryResult{Receipt: receipt, Purge: batch}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) ConfirmTask(taskID string, req model.ConfirmTaskRequest) (*model.Task, *model.Receipt, error) {
	if req.Operator == "" {
		return nil, nil, errValidation("operator is required")
	}
	var task *model.Task
	var receipt *model.Receipt
	err := s.store.Update(func(st *model.State) error {
		current := st.Tasks[taskID]
		if current == nil {
			return errNotFound("task %s", taskID)
		}
		now := s.clock()
		version := st.AdvanceVersion()
		current.Status = model.TaskRunning
		current.ConfirmedBy = req.Operator
		current.ConfirmedAt = &now
		current.UpdatedAt = now
		for _, ref := range st.References {
			if ref.LockedByTask == taskID {
				ref.LockedByTask = ""
				ref.UpdatedAt = now
			}
		}
		for _, batch := range st.Purges {
			for i := range batch.Targets {
				if batch.Targets[i].LockedByTask == taskID {
					batch.Targets[i].LockedByTask = ""
				}
			}
		}
		receipt = s.startReceipt(st, version, "task_confirm", req.Operator, model.PurgeScope{})
		receipt.Status = model.ReceiptSucceeded
		receipt.ProcessingStatus = "reconfirmed"
		receipt.Detail = req.Reason
		st.AddReceipt(receipt)
		copy := *current
		task = &copy
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return task, receipt, nil
}
