package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"sdkdep/internal/model"
)

// StateStore persists program state under a state directory and writes
// immutable JSON snapshots under a separate snapshots directory.
type StateStore struct {
	StateDir    string
	SnapshotDir string
	Clock       func() time.Time
}

func NewStateStore(stateDir, snapshotDir string) *StateStore {
	return &StateStore{
		StateDir:    stateDir,
		SnapshotDir: snapshotDir,
		Clock:       func() time.Time { return time.Now().UTC() },
	}
}

func (s *StateStore) Now() time.Time {
	return s.Clock().Truncate(time.Second)
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return json.Unmarshal(data, target)
}

// Snapshot writes an immutable, content-addressed JSON file and returns its
// path. Snapshots are never overwritten.
func (s *StateStore) Snapshot(kind string, value any) (string, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	name := fmt.Sprintf("%s-%s.json", kind, hex.EncodeToString(sum[:])[:12])
	path := filepath.Join(s.SnapshotDir, name)
	if err := writeJSON(path, value); err != nil {
		return "", err
	}
	return path, nil
}

func (s *StateStore) pendingPath() string {
	return filepath.Join(s.StateDir, "pending_fields.json")
}

func (s *StateStore) LoadPending() ([]model.PendingField, error) {
	var pending []model.PendingField
	if err := readJSON(s.pendingPath(), &pending); err != nil {
		return nil, err
	}
	return pending, nil
}

// AddPending appends an unknown field. Duplicate (source, record, field path)
// entries are merged rather than duplicated; the value is still preserved.
func (s *StateStore) AddPending(field model.PendingField) error {
	pending, err := s.LoadPending()
	if err != nil {
		return err
	}
	for i := range pending {
		if pending[i].Source == field.Source &&
			pending[i].RecordID == field.RecordID &&
			pending[i].FieldPath == field.FieldPath {
			pending[i].Value = field.Value
			pending[i].RawRecord = field.RawRecord
			return writeJSON(s.pendingPath(), pending)
		}
	}
	pending = append(pending, field)
	sort.Slice(pending, func(i, j int) bool {
		return pending[i].ID < pending[j].ID
	})
	return writeJSON(s.pendingPath(), pending)
}

func (s *StateStore) receiptPath() string {
	return filepath.Join(s.StateDir, "receipts.json")
}

func (s *StateStore) LoadReceipts() ([]model.Receipt, error) {
	var receipts []model.Receipt
	if err := readJSON(s.receiptPath(), &receipts); err != nil {
		return nil, err
	}
	return receipts, nil
}

// SaveReceipts replaces the receipt log and takes an immutable snapshot.
func (s *StateStore) SaveReceipts(receipts []model.Receipt) (string, error) {
	if err := writeJSON(s.receiptPath(), receipts); err != nil {
		return "", err
	}
	return s.Snapshot("receipts", receipts)
}

func (s *StateStore) approvalPath() string {
	return filepath.Join(s.StateDir, "approvals.json")
}

func (s *StateStore) LoadApprovals() ([]model.Approval, error) {
	var approvals []model.Approval
	if err := readJSON(s.approvalPath(), &approvals); err != nil {
		return nil, err
	}
	return approvals, nil
}

// UpsertApproval stores an approval and always snapshots it. When an approval
// already exists, its previous values are appended to History first so no old
// value is lost.
func (s *StateStore) UpsertApproval(incoming model.Approval) (model.Approval, string, error) {
	approvals, err := s.LoadApprovals()
	if err != nil {
		return model.Approval{}, "", err
	}

	for i := range approvals {
		if approvals[i].ID == incoming.ID {
			previous := approvals[i]
			incoming.History = append(append([]model.ApprovalRevision{}, previous.History...),
				model.ApprovalRevision{
					Reason:    previous.Reason,
					Status:    previous.Status,
					ExpiresAt: previous.ExpiresAt,
					ChangedAt: previous.UpdatedAt,
				})
			approvals[i] = incoming
			if err := writeJSON(s.approvalPath(), approvals); err != nil {
				return model.Approval{}, "", err
			}
			path, err := s.Snapshot("approval", incoming)
			return incoming, path, err
		}
	}

	approvals = append(approvals, incoming)
	if err := writeJSON(s.approvalPath(), approvals); err != nil {
		return model.Approval{}, "", err
	}
	path, err := s.Snapshot("approval", incoming)
	return incoming, path, err
}
