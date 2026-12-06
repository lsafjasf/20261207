package engine

import (
	"fmt"
	"strings"

	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

// CorrectRequest is the input for a user preference correction.
type CorrectRequest struct {
	UserID   string `json:"user_id"`
	Key      string `json:"key"`
	NewValue string `json:"new_value"`
	Reason   string `json:"reason"`
	Operator string `json:"operator"`
}

// CorrectPreference records the correction version and rollback point (both
// retaining old values), walks the reference graph to the affected set,
// verifies resource leases, and reconciles every unlocked object. Locked
// and already-sent objects keep their old values; failed recomputations are
// retained in the pending-recompute list with execution records.
func (e *Engine) CorrectPreference(req CorrectRequest) (*model.ReconcileReport, error) {
	req.Key = strings.TrimSpace(req.Key)
	req.NewValue = strings.TrimSpace(req.NewValue)
	if req.Key == "" || req.NewValue == "" {
		return nil, fmt.Errorf("%w: key and new_value are required", ErrInvalid)
	}
	if req.Operator == "" {
		req.Operator = "user"
	}
	now := e.currentTime()

	var report *model.ReconcileReport
	err := e.store.Update(func(st *store.State) error {
		pref := st.Preferences[req.Key]
		if pref == nil {
			return fmt.Errorf("%w: preference %q has not been seeded", ErrNotFound, req.Key)
		}
		if req.UserID != "" && pref.UserID != req.UserID {
			return fmt.Errorf("%w: user %q does not own preference %q", ErrInvalid, req.UserID, req.Key)
		}
		rootID := RootPreferenceID
		if req.Key != PreferenceKey {
			rootID = fmt.Sprintf("pref:%s:%s", pref.UserID, req.Key)
		}
		root, rootOK := st.Graph.Nodes[rootID]
		if st.Graph == nil || !rootOK {
			return fmt.Errorf("%w: reference graph root %s missing", ErrNotFound, rootID)
		}
		if req.NewValue == pref.Value {
			return fmt.Errorf("%w: new value %q equals current value", ErrConflict, req.NewValue)
		}

		oldValue := pref.Value
		fromVersion := pref.Version
		toVersion := fromVersion + 1

		// Rollback point freezes the old preference and every object.
		rp := model.RollbackPoint{
			ID: nextSeqID(st, "rb"), Seq: len(st.Rollbacks) + 1, CreatedAt: now,
			PreferenceKey: req.Key, PreferenceVersion: fromVersion, PreferenceValue: oldValue,
			ObjectSnapshots: map[string]model.ObjectSnapshot{},
		}
		for id, obj := range st.Objects {
			rp.ObjectSnapshots[id] = model.ObjectSnapshot{
				Content: obj.Content, ContentVersion: obj.ContentVersion, Status: obj.Status,
			}
		}
		st.Rollbacks = append(st.Rollbacks, rp)

		// Correction record keeps the old version/value alongside the new.
		corr := model.Correction{
			ID: nextSeqID(st, "corr"), Seq: len(st.Corrections) + 1,
			UserID: pref.UserID, PreferenceKey: req.Key,
			FromVersion: fromVersion, ToVersion: toVersion,
			OldValue: oldValue, NewValue: req.NewValue,
			Reason: req.Reason, Operator: req.Operator, CreatedAt: now,
			RollbackPointID: rp.ID,
		}
		st.Corrections = append(st.Corrections, corr)
		st.Rollbacks[len(st.Rollbacks)-1].CorrectionID = corr.ID

		// Apply the corrected preference; the correction version advances.
		pref.Value = req.NewValue
		pref.Version = toVersion
		pref.UpdatedAt = now
		root.Label = fmt.Sprintf("用户偏好 %s=%s（v%d，已纠正）", req.Key, req.NewValue, toVersion)
		st.Graph.Nodes[rootID] = root

		// Locate every affected object along reverse reference edges.
		hits := st.Graph.ReverseBFS(rootID)

		rep := &model.ReconcileReport{
			ID: nextSeqID(st, "rpt"), Seq: len(st.Reports) + 1,
			CorrectionID: corr.ID, At: now, UserID: pref.UserID,
			PreferenceKey: req.Key, RootPreferenceID: rootID,
			OldValue: oldValue, NewValue: req.NewValue,
			TotalAffected: len(hits), Counts: map[string]int{},
			Entries: []model.DiffEntry{}, LeaseChecks: []model.LeaseCheck{},
		}

		// BFS order ensures cache mirrors see already refreshed targets.
		for _, hit := range hits {
			entry := e.reconcileEntry(st, hit, pref, now, rep)
			rep.Counts[entry.Decision]++
			rep.Entries = append(rep.Entries, entry)
		}

		corr.ReportID = rep.ID
		st.Corrections[len(st.Corrections)-1] = corr
		st.Reports = append(st.Reports, *rep)

		appendHistory(st, now, "preference_corrected", rootID,
			fmt.Sprintf("偏好 %s 由 %q(v%d) 纠正为 %q(v%d)；影响对象 %d 个",
				req.Key, oldValue, fromVersion, req.NewValue, toVersion, len(hits)),
			map[string]any{
				"correction_id": corr.ID, "rollback_point_id": rp.ID,
				"report_id": rep.ID, "old_value": oldValue, "new_value": req.NewValue,
				"from_version": fromVersion, "to_version": toVersion,
				"counts": rep.Counts,
			})
		report = rep
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}
