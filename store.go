package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// repository 负责内存状态与 JSON 文件之间的持久化。
type repository struct {
	mu   sync.Mutex
	path string
	data *Store
}

func openRepository(path string) (*repository, error) {
	repo := &repository{path: path, data: newStore()}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return repo, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return repo, nil
	}
	if err := json.Unmarshal(raw, repo.data); err != nil {
		return nil, fmt.Errorf("解析存储文件失败: %w", err)
	}
	return repo, nil
}

// save 将状态原子写入 JSON 文件（临时文件 + rename）。
func (r *repository) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(r.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

func newID(prefix string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return prefix + "_" + hex.EncodeToString(buf)
}

// addReceiptLocked 记录回执；调用方需已持有锁。
func (r *repository) addReceiptLocked(action, subjectID, detail string) *Receipt {
	rc := &Receipt{
		ID:        newID("rcpt"),
		Action:    action,
		SubjectID: subjectID,
		Detail:    detail,
		CreatedAt: time.Now().UTC(),
	}
	r.data.Receipts[rc.ID] = rc
	return rc
}

// recomputeReferencesLocked 在某译法变化后重新计算引用关系：
// 按语义键重新匹配所有记忆，更新 References，并为不再等价
// （相似偏好但并非同一事实）的组合记录冲突。
func (r *repository) recomputeReferencesLocked(changed *Translation) {
	now := time.Now().UTC()
	matched := map[string]bool{}
	for _, mem := range r.data.Memories {
		if mem.ID == changed.MemoryID {
			continue
		}
		if semanticKeyOf(mem.OriginalText) == changed.SemanticKey {
			matched[mem.ID] = true
		}
	}
	previous := map[string]bool{}
	for _, id := range changed.References {
		previous[id] = true
	}
	// 之前等价、现在不再等价 → 记录冲突。
	for id := range previous {
		if matched[id] {
			continue
		}
		conflict := &Conflict{
			ID:            newID("cfl"),
			MemoryID:      changed.MemoryID,
			TranslationID: changed.ID,
			OtherMemoryID: id,
			Reason:        "译法变化后语义不再等价：相似偏好并非同一事实",
			CreatedAt:     now,
		}
		r.data.Conflicts[conflict.ID] = conflict
		r.addReceiptLocked("conflict.recorded", conflict.ID,
			fmt.Sprintf("译法 %s 与记忆 %s 语义分歧", changed.ID, id))
	}
	changed.References = changed.References[:0]
	for id := range matched {
		changed.References = append(changed.References, id)
	}
	sort.Strings(changed.References)
	changed.UpdatedAt = now
}

// recomputeAllReferencesLocked 重新计算全部译法的引用关系。
func (r *repository) recomputeAllReferencesLocked() {
	for _, mem := range r.data.Memories {
		for _, tr := range mem.Translations {
			r.recomputeReferencesLocked(tr)
		}
	}
}
