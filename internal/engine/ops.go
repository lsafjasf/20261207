package engine

import (
	"fmt"
	"sort"
	"time"

	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

// RetryResult reports one pending-item execution and cascaded cache refreshes.
type RetryResult struct {
	Item           model.PendingItem `json:"item"`
	OK             bool              `json:"ok"`
	UpdatedObjects []string          `json:"updated_objects"`
	Error          string            `json:"error,omitempty"`
}

// AcquireLockRequest requests a resource lease on an object.
type AcquireLockRequest struct {
	ObjectID   string        `json:"object_id"`
	Owner      string        `json:"owner"`
	Reason     string        `json:"reason"`
	TTL        time.Duration `json:"-"`
	TTLSeconds int           `json:"ttl_seconds"`
}

// RollbackResult summarises an executed rollback point.
type RollbackResult struct {
	PointID           string    `json:"point_id"`
	PreferenceKey     string    `json:"preference_key"`
	PreferenceValue   string    `json:"preference_value"`
	PreferenceVersion int       `json:"preference_version"`
	RestoredObjects   []string  `json:"restored_objects"`
	ExecutedAt        time.Time `json:"executed_at"`
}

// SetMockFault toggles a simulated recompute failure for an object.
func (e *Engine) SetMockFault(objectID string, on bool, message string) {
	e.mock.SetFault(objectID, on, message)
}

// RetryPending retries one pending item (by queue id or object id), retains
// the new execution record, and cascades refresh to unlocked cache nodes
// that mirror the retried object.
func (e *Engine) RetryPending(key string) (*RetryResult, error) {
	now := e.currentTime()
	var out *RetryResult
	err := e.store.Update(func(st *store.State) error {
		idx := -1
		for i := range st.Pending {
			if st.Pending[i].ID == key || st.Pending[i].ObjectID == key {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("%w: pending item %q", ErrNotFound, key)
		}
		out = retryPendingLocked(e, st, idx, now)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RetryAllPending retries every open pending item in queue order.
func (e *Engine) RetryAllPending() ([]RetryResult, error) {
	now := e.currentTime()
	var results []RetryResult
	err := e.store.Update(func(st *store.State) error {
		for i := 0; i < len(st.Pending); i++ {
			if st.Pending[i].Status != model.PendingStatusOpen {
				continue
			}
			results = append(results, *retryPendingLocked(e, st, i, now))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

func retryPendingLocked(e *Engine, st *store.State, idx int, now time.Time) *RetryResult {
	item := &st.Pending[idx]
	res := &RetryResult{Item: *item, UpdatedObjects: []string{}}
	pref := st.Preferences[item.PreferenceKey]
	node, nodeOK := st.Graph.Nodes[item.ObjectID]
	if pref == nil || !nodeOK {
		res.Error = "pending item references missing preference or graph node"
		return res
	}

	item.Attempts++
	exec := model.Execution{Attempt: item.Attempts, At: now}
	content, err := e.buildFor(st, node, pref)
	if err != nil {
		exec.OK = false
		exec.Error = err.Error()
		item.Executions = append(item.Executions, exec)
		item.LastError = err.Error()
		item.UpdatedAt = now
		res.Item = *item
		res.Error = err.Error()
		return res
	}

	obj := st.Objects[item.ObjectID]
	if obj != nil && content != obj.Content {
		obj.Content = content
		obj.ContentVersion++
		obj.InputVersion = pref.Version
		obj.Status = "active"
		obj.UpdatedAt = now
		res.UpdatedObjects = append(res.UpdatedObjects, item.ObjectID)
	}
	exec.OK = true
	if obj != nil {
		exec.OutputVersion = obj.ContentVersion
	}
	exec.ContentPreview = preview(content, 100)
	item.Executions = append(item.Executions, exec)
	item.Status = model.PendingStatusResolved
	item.LastError = ""
	item.UpdatedAt = now

	// Cascade: refresh unlocked cache mirrors referencing this object.
	for _, depID := range st.Graph.Dependents(item.ObjectID) {
		depNode := st.Graph.Nodes[depID]
		if depNode.Kind != "cache" {
			continue
		}
		if l := latestLock(st, depID); l != nil && l.Active(now) {
			continue
		}
		depObj := st.Objects[depID]
		if depObj == nil {
			continue
		}
		cached, cerr := e.buildFor(st, depNode, pref)
		if cerr != nil {
			appendHistory(st, now, "recompute_cascade_failed", depID,
				"级联刷新缓存失败: "+cerr.Error(), nil)
			continue
		}
		if cached != depObj.Content {
			depObj.Content = cached
			depObj.ContentVersion++
			depObj.UpdatedAt = now
			res.UpdatedObjects = append(res.UpdatedObjects, depID)
		}
	}

	appendHistory(st, now, "recompute_retry_succeeded", item.ObjectID,
		fmt.Sprintf("待重算项 %s 第 %d 次执行成功，更新对象 %v", item.ID, item.Attempts, res.UpdatedObjects),
		map[string]any{"pending_id": item.ID, "attempts": item.Attempts, "updated_objects": res.UpdatedObjects})
	res.OK = true
	res.Item = *item
	return res
}

// AcquireLock creates a resource lease on an object.
func (e *Engine) AcquireLock(req AcquireLockRequest) (*model.Lock, error) {
	if req.ObjectID == "" {
		return nil, fmt.Errorf("%w: object_id required", ErrInvalid)
	}
	ttl := req.TTL
	if ttl <= 0 && req.TTLSeconds > 0 {
		ttl = time.Duration(req.TTLSeconds) * time.Second
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	if req.Owner == "" {
		req.Owner = "anonymous"
	}
	now := e.currentTime()
	var out *model.Lock
	err := e.store.Update(func(st *store.State) error {
		obj := st.Objects[req.ObjectID]
		if obj == nil {
			return fmt.Errorf("%w: object %q", ErrNotFound, req.ObjectID)
		}
		if l := latestLock(st, req.ObjectID); l != nil && l.Active(now) {
			return fmt.Errorf("%w: object %s already held by active lease %s", ErrConflict, req.ObjectID, l.ID)
		}
		lock := model.Lock{
			ID: nextSeqID(st, "lock"), ObjectID: req.ObjectID, Owner: req.Owner,
			Reason: req.Reason, AcquiredAt: now, ExpiresAt: now.Add(ttl),
			Status:               model.LockStatusActive,
			LockedContent:        obj.Content,
			LockedContentVersion: obj.ContentVersion,
		}
		st.Locks = append(st.Locks, lock)
		obj.Status = "locked"
		appendHistory(st, now, "lock_acquired", req.ObjectID,
			fmt.Sprintf("租约 %s 由 %s 获取，TTL=%s", lock.ID, req.Owner, ttl),
			map[string]any{"lock_id": lock.ID, "expires_at": lock.ExpiresAt})
		out = &lock
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReleaseLock revokes a lease.
func (e *Engine) ReleaseLock(lockID, operator string) (*model.Lock, error) {
	now := e.currentTime()
	var out *model.Lock
	err := e.store.Update(func(st *store.State) error {
		idx := -1
		for i := range st.Locks {
			if st.Locks[i].ID == lockID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("%w: lock %q", ErrNotFound, lockID)
		}
		l := &st.Locks[idx]
		if l.RevokedAt == nil && l.Status != model.LockStatusReleased {
			ts := now
			l.RevokedAt = &ts
			l.Status = model.LockStatusReleased
			if obj := st.Objects[l.ObjectID]; obj != nil {
				if other := latestLock(st, l.ObjectID); other == nil || !other.Active(now) {
					obj.Status = "active"
				}
			}
			appendHistory(st, now, "lock_released", l.ObjectID,
				fmt.Sprintf("租约 %s 由 %s 释放", lockID, operator),
				map[string]any{"lock_id": lockID, "operator": operator})
		}
		cp := *l
		out = &cp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RenewLock extends an active lease.
func (e *Engine) RenewLock(lockID string, ttlSeconds int) (*model.Lock, error) {
	now := e.currentTime()
	ttl := time.Hour
	if ttlSeconds > 0 {
		ttl = time.Duration(ttlSeconds) * time.Second
	}
	var out *model.Lock
	err := e.store.Update(func(st *store.State) error {
		for i := range st.Locks {
			l := &st.Locks[i]
			if l.ID != lockID {
				continue
			}
			if !l.Active(now) {
				return fmt.Errorf("%w: lock %s is not active (status=%s)", ErrConflict, lockID, l.Status)
			}
			l.ExpiresAt = now.Add(ttl)
			appendHistory(st, now, "lock_renewed", l.ObjectID,
				fmt.Sprintf("租约 %s 续约 TTL=%s，新到期=%s", lockID, ttl, l.ExpiresAt.Format(time.RFC3339)),
				map[string]any{"lock_id": lockID, "expires_at": l.ExpiresAt})
			cp := *l
			out = &cp
			return nil
		}
		return fmt.Errorf("%w: lock %q", ErrNotFound, lockID)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Rollback restores the old preference value and object snapshots recorded
// in a rollback point. The rollback record itself is retained with the old
// values and an execution timestamp.
func (e *Engine) Rollback(pointID string) (*RollbackResult, error) {
	now := e.currentTime()
	var out *RollbackResult
	err := e.store.Update(func(st *store.State) error {
		idx := -1
		for i := range st.Rollbacks {
			if st.Rollbacks[i].ID == pointID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("%w: rollback point %q", ErrNotFound, pointID)
		}
		rp := &st.Rollbacks[idx]
		ts := now
		rp.ExecutedAt = &ts

		if pref := st.Preferences[rp.PreferenceKey]; pref != nil {
			pref.Value = rp.PreferenceValue
			pref.Version = rp.PreferenceVersion
			pref.UpdatedAt = now
		}
		if rootObj := st.Objects[RootPreferenceID]; rootObj != nil && rp.PreferenceKey == PreferenceKey {
			rootObj.Content = RenderPreference(rp.PreferenceValue, rp.PreferenceVersion)
			rootObj.ContentVersion = rp.PreferenceVersion
			rootObj.InputVersion = rp.PreferenceVersion
			rootObj.Status = "active"
			rootObj.UpdatedAt = now
		}

		restored := make([]string, 0, len(rp.ObjectSnapshots))
		for id, snap := range rp.ObjectSnapshots {
			obj := st.Objects[id]
			if obj == nil {
				continue
			}
			obj.Content = snap.Content
			obj.ContentVersion = snap.ContentVersion
			obj.Status = snap.Status
			obj.UpdatedAt = now
			restored = append(restored, id)
		}
		sort.Strings(restored)
		appendHistory(st, now, "rollback_executed", rp.ID,
			fmt.Sprintf("回退点 %s 已恢复偏好 %q(v%d) 与 %d 个对象旧值",
				rp.ID, rp.PreferenceValue, rp.PreferenceVersion, len(restored)),
			map[string]any{"rollback_point_id": rp.ID, "restored_objects": restored})
		out = &RollbackResult{
			PointID: rp.ID, PreferenceKey: rp.PreferenceKey,
			PreferenceValue: rp.PreferenceValue, PreferenceVersion: rp.PreferenceVersion,
			RestoredObjects: restored, ExecutedAt: now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
