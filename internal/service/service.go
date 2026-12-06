package service

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"memoryd/internal/mock"
	"memoryd/internal/model"
	"memoryd/internal/store"
)

type Service struct {
	store *store.Store
	mock  *mock.Source
	now   func() time.Time
}

func New(st *store.Store, source *mock.Source) *Service {
	if source == nil {
		source = mock.New()
	}
	return &Service{store: st, mock: source, now: time.Now}
}

func NewWithClock(st *store.Store, source *mock.Source, now func() time.Time) *Service {
	s := New(st, source)
	s.now = now
	return s
}

func (s *Service) clock() time.Time { return s.now().UTC() }

func (s *Service) CreateMemory(req model.CreateMemoryRequest) (*model.Memory, *model.Receipt, error) {
	if req.Operator == "" {
		return nil, nil, errValidation("operator is required")
	}
	input := req.Memory
	if err := validateMemoryInput(input); err != nil {
		return nil, nil, err
	}

	var memory *model.Memory
	var receipt *model.Receipt
	err := s.store.Update(func(st *model.State) error {
		now := s.clock()
		version := st.AdvanceVersion()
		if existing := st.Memories[input.ID]; existing != nil {
			return errConflict("memory %s already exists", input.ID)
		}
		blocked := s.resurrectionBlock(st, input, "manual", "memories[0]")
		receipt = s.startReceipt(st, version, "create", req.Operator, model.PurgeScope{MemoryIDs: []string{input.ID}})
		if blocked != nil {
			receipt.Status = model.ReceiptBlocked
			receipt.ProcessingStatus = "rejected"
			receipt.BlockedAt = blocked
			receipt.Blocks = []model.BlockedLocation{*blocked}
			receipt.Detail = "deleted memory cannot be recreated under the same identity"
			st.AddReceipt(receipt)
			return nil
		}
		for _, sourceID := range input.DerivedFrom {
			if st.Tombstones[sourceID] != nil {
				loc := &model.BlockedLocation{
					Kind: "derived_reference", ID: sourceID, Path: "memory.derived_from",
					MemoryID: input.ID, Reason: "tombstone_derived_reference",
					Detail: "source memory is under a deletion tombstone",
				}
				receipt.Status = model.ReceiptBlocked
				receipt.ProcessingStatus = "rejected"
				receipt.BlockedAt = loc
				receipt.Blocks = []model.BlockedLocation{*loc}
				receipt.Detail = "derived memory points at a deleted source"
				st.AddReceipt(receipt)
				return nil
			}
			if st.Memories[sourceID] == nil {
				return errValidation("derived_from source %s does not exist", sourceID)
			}
		}
		memory = s.memoryFromInput(input, "manual", now, input.Version)
		memory.Version = maxInt(input.Version, 1)
		st.Memories[memory.ID] = memory
		for i, sourceID := range input.DerivedFrom {
			refID := fmt.Sprintf("ref-%s-%d", memory.ID, i+1)
			st.References[refID] = &model.DerivedReference{
				ID: refID, SourceMemoryID: sourceID, DerivedMemoryID: memory.ID,
				Kind: "derived", Path: fmt.Sprintf("memories/%s/derived_from[%d]", memory.ID, i),
				Version: memory.Version, Status: model.RefActive,
				CreatedAt: now, UpdatedAt: now,
			}
		}
		receipt.Status = model.ReceiptSucceeded
		receipt.ProcessingStatus = "committed"
		receipt.MemoryIDs = []string{memory.ID}
		st.AddReceipt(receipt)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if receipt != nil && receipt.Status == model.ReceiptBlocked {
		return nil, receipt, nil
	}
	return memory, receipt, nil
}

func (s *Service) GetMemory(id string) (*model.Memory, error) {
	var out *model.Memory
	s.store.View(func(st *model.State) {
		if m := st.Memories[id]; m != nil {
			copy := *m
			cloneSlice := append([]string(nil), m.DerivedFrom...)
			copy.DerivedFrom = cloneSlice
			out = &copy
		}
	})
	if out == nil {
		return nil, errNotFound("memory %s", id)
	}
	return out, nil
}

func (s *Service) ListMemories() []*model.Memory {
	var out []*model.Memory
	s.store.View(func(st *model.State) {
		for _, m := range st.Memories {
			copy := *m
			out = append(out, &copy)
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) ListTombstones() []*model.Tombstone {
	var out []*model.Tombstone
	s.store.View(func(st *model.State) {
		for _, t := range st.Tombstones {
			copy := *t
			out = append(out, &copy)
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) GetTombstone(memoryID string) (*model.Tombstone, error) {
	var out *model.Tombstone
	s.store.View(func(st *model.State) {
		if t := st.Tombstones[memoryID]; t != nil {
			copy := *t
			out = &copy
			return
		}
		for _, t := range st.Tombstones {
			if t.ID == memoryID {
				copy := *t
				out = &copy
				return
			}
		}
	})
	if out == nil {
		return nil, errNotFound("tombstone for memory %s", memoryID)
	}
	return out, nil
}

func (s *Service) ListReferences(memoryID string) []*model.DerivedReference {
	var out []*model.DerivedReference
	s.store.View(func(st *model.State) {
		for _, ref := range st.References {
			if memoryID == "" || ref.SourceMemoryID == memoryID || ref.DerivedMemoryID == memoryID {
				copy := *ref
				out = append(out, &copy)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) ListReceipts() []*model.Receipt {
	var out []*model.Receipt
	s.store.View(func(st *model.State) {
		out = append(out, st.Receipts...)
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out
}

func (s *Service) GetReceipt(id string) (*model.Receipt, error) {
	var out *model.Receipt
	s.store.View(func(st *model.State) {
		for _, receipt := range st.Receipts {
			if receipt.ID == id {
				copy := *receipt
				out = &copy
				return
			}
		}
	})
	if out == nil {
		return nil, errNotFound("receipt %s", id)
	}
	return out, nil
}

func (s *Service) ListPurges() []*model.PurgeBatch {
	var out []*model.PurgeBatch
	s.store.View(func(st *model.State) {
		for _, batch := range st.Purges {
			copy := *batch
			out = append(out, &copy)
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) GetPurge(id string) (*model.PurgeBatch, error) {
	var out *model.PurgeBatch
	s.store.View(func(st *model.State) {
		if batch := st.Purges[id]; batch != nil {
			copy := *batch
			out = &copy
		}
	})
	if out == nil {
		return nil, errNotFound("purge %s", id)
	}
	return out, nil
}

func (s *Service) ListTasks() []*model.Task {
	var out []*model.Task
	s.store.View(func(st *model.State) {
		for _, task := range st.Tasks {
			copy := *task
			out = append(out, &copy)
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) SeedTask(task model.Task) error {
	return s.store.Update(func(st *model.State) error {
		if task.ID == "" {
			return errValidation("task id is required")
		}
		if task.Status == "" {
			task.Status = model.TaskRunning
		}
		task.UpdatedAt = s.clock()
		copy := task
		st.Tasks[task.ID] = &copy
		return nil
	})
}

func (s *Service) SeedReference(ref model.DerivedReference) error {
	return s.store.Update(func(st *model.State) error {
		if ref.ID == "" || ref.SourceMemoryID == "" {
			return errValidation("reference id and source_memory_id are required")
		}
		now := s.clock()
		if ref.Status == "" {
			ref.Status = model.RefActive
		}
		if ref.Version == 0 {
			ref.Version = 1
		}
		if ref.CreatedAt.IsZero() {
			ref.CreatedAt = now
		}
		ref.UpdatedAt = now
		copy := ref
		st.References[ref.ID] = &copy
		return nil
	})
}

func (s *Service) ListBackups() []*model.Backup {
	var out []*model.Backup
	s.store.View(func(st *model.State) {
		for _, b := range st.Backups {
			copy := *b
			out = append(out, &copy)
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) GetBackup(id string) (*model.Backup, error) {
	var out *model.Backup
	s.store.View(func(st *model.State) {
		if b := st.Backups[id]; b != nil {
			copy := *b
			out = &copy
		}
	})
	if out == nil {
		return nil, errNotFound("backup %s", id)
	}
	return out, nil
}

func (s *Service) PutBackup(b model.Backup) error {
	return s.store.Update(func(st *model.State) error {
		if b.ID == "" {
			return errValidation("backup id is required")
		}
		if b.CapturedAt.IsZero() {
			b.CapturedAt = s.clock()
		}
		if b.Version == 0 {
			b.Version = 1
		}
		copy := b
		st.Backups[b.ID] = &copy
		return nil
	})
}

func (s *Service) ListRestores() []*model.RestoreRecord {
	var out []*model.RestoreRecord
	s.store.View(func(st *model.State) {
		for _, r := range st.Restores {
			copy := *r
			out = append(out, &copy)
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Service) GetRestore(id string) (*model.RestoreRecord, error) {
	var out *model.RestoreRecord
	s.store.View(func(st *model.State) {
		if r := st.Restores[id]; r != nil {
			copy := *r
			out = &copy
		}
	})
	if out == nil {
		return nil, errNotFound("restore %s", id)
	}
	return out, nil
}

func (s *Service) ListHistory() []*model.HistorySnapshot {
	var out []*model.HistorySnapshot
	s.store.View(func(st *model.State) {
		out = append(out, st.History...)
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out
}

func (s *Service) GetHistory(id string) (*model.HistorySnapshot, error) {
	var out *model.HistorySnapshot
	s.store.View(func(st *model.State) {
		for _, snapshot := range st.History {
			if snapshot.ID == id {
				copy := *snapshot
				out = &copy
				return
			}
		}
	})
	if out == nil {
		return nil, errNotFound("history snapshot %s", id)
	}
	return out, nil
}

func (s *Service) CreateBackup(req model.BackupRequest) (*model.Backup, error) {
	if req.ID == "" {
		return nil, errValidation("backup id is required")
	}
	now := s.clock()
	captured := req.CapturedAt
	if captured.IsZero() {
		captured = now
	}
	backup := model.Backup{
		ID: req.ID, Version: maxInt(req.Version, 1), CapturedAt: captured.UTC(),
		Tasks: req.Tasks,
	}
	for _, input := range req.Memories {
		m := s.memoryFromInput(input, "backup", captured, maxInt(input.Version, 1))
		m.Status = model.MemoryActive
		m.CapturedAt = &captured
		backup.Memories = append(backup.Memories, *m)
	}
	for _, input := range req.References {
		ref := model.DerivedReference{
			ID: input.ID, SourceMemoryID: input.SourceMemoryID, DerivedMemoryID: input.DerivedMemoryID,
			Kind: input.Kind, Path: input.Path, Version: maxInt(input.Version, 1),
			Status: model.RefActive, LockedByTask: input.LockedByTask, CreatedAt: captured, UpdatedAt: captured,
		}
		backup.References = append(backup.References, ref)
	}
	if err := s.PutBackup(backup); err != nil {
		return nil, err
	}
	return &backup, nil
}

func (s *Service) startReceipt(st *model.State, version int64, operation, operator string, scope model.PurgeScope) *model.Receipt {
	return &model.Receipt{
		ID: fmt.Sprintf("receipt-%06d", version), Version: version,
		Operation: operation, Status: model.ReceiptPending,
		ProcessingStatus: "processing", Scope: scope, Operator: operator,
		CreatedAt: s.clock(),
	}
}

func (s *Service) memoryFromInput(input model.MemoryInput, source string, now time.Time, version int) *model.Memory {
	origin := input.OriginKey
	if origin == "" {
		origin = originKey(input.Kind, input.Content)
	}
	return &model.Memory{
		ID: input.ID, Kind: input.Kind, Content: input.Content,
		SessionID: input.SessionID, PackageID: input.PackageID,
		Version: maxInt(version, 1), Status: model.MemoryActive,
		DerivedFrom: append([]string(nil), input.DerivedFrom...),
		OriginKey:   origin, OriginSource: source, OriginVersion: maxInt(version, 1),
		CapturedAt: input.CapturedAt,
		ExpiredAt:  input.ExpiredAt, Expired: input.ExpiredAt != nil && !input.ExpiredAt.After(now),
		CreatedAt: now, UpdatedAt: now,
	}
}

func validateMemoryInput(input model.MemoryInput) error {
	if strings.TrimSpace(input.ID) == "" {
		return errValidation("memory id is required")
	}
	if strings.TrimSpace(input.Kind) == "" {
		return errValidation("memory kind is required")
	}
	if input.Version < 0 {
		return errValidation("memory version cannot be negative")
	}
	return nil
}

func originKey(kind, content string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(content), " "))
	sum := sha256.Sum256([]byte(kind + "|" + normalized))
	return fmt.Sprintf("%x", sum)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func stateHash(st *model.State) string {
	payload, _ := json.Marshal(struct {
		Memories   any `json:"memories"`
		References any `json:"references"`
		Tombstones any `json:"tombstones"`
		Tasks      any `json:"tasks"`
	}{st.Memories, st.References, st.Tombstones, st.Tasks})
	sum := sha256.Sum256(payload)
	return fmt.Sprintf("%x", sum)
}

func (s *Service) GetTask(id string) (*model.Task, error) {
	var out *model.Task
	s.store.View(func(st *model.State) {
		if task := st.Tasks[id]; task != nil {
			copy := *task
			out = &copy
		}
	})
	if out == nil {
		return nil, errNotFound("task %s", id)
	}
	return out, nil
}
