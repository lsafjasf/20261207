package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"
)

// findTranslation 在所有记忆中按 ID 查找译法。
func (s *server) findTranslation(id string) (*Translation, error) {
	for _, mem := range s.repo.data.Memories {
		for _, tr := range mem.Translations {
			if tr.ID == id {
				return tr, nil
			}
		}
	}
	return nil, errNotFound
}

type updateTranslationRequest struct {
	Text string `json:"text"`
}

// handleUpdateTranslation 旧译法变化：版本号递增，并重新计算引用。
func (s *server) handleUpdateTranslation(w http.ResponseWriter, r *http.Request) {
	var req updateTranslationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Text == "" {
		writeError(w, http.StatusBadRequest, "需要 text 字段")
		return
	}
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()
	tr, err := s.findTranslation(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "译法不存在")
		return
	}
	tr.Text = req.Text
	tr.SemanticKey = semanticKeyOf(req.Text)
	tr.Version++
	tr.Source = "human"
	s.repo.recomputeReferencesLocked(tr)
	s.repo.addReceiptLocked("translation.updated", tr.ID,
		fmt.Sprintf("译法变更到 v%d，已重新计算引用", tr.Version))
	if mem, ok := s.repo.data.Memories[tr.MemoryID]; ok {
		mem.UpdatedAt = time.Now().UTC()
	}
	if err := s.repo.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tr)
}

// handleCompare 是带权限的服务入口：对照两条记忆的语义，
// 说明它们是同一事实还是相似但不同的偏好。
func (s *server) handleCompare(w http.ResponseWriter, r *http.Request) {
	aID, bID := r.URL.Query().Get("a"), r.URL.Query().Get("b")
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()
	a, okA := s.repo.data.Memories[aID]
	b, okB := s.repo.data.Memories[bID]
	if !okA || !okB {
		writeError(w, http.StatusNotFound, "记忆不存在")
		return
	}
	keyA, keyB := semanticKeyOf(a.OriginalText), semanticKeyOf(b.OriginalText)
	same := keyA == keyB
	verdict := "相似偏好但并非同一事实"
	if same {
		verdict = "同一事实的不同语言表达"
	}
	s.repo.addReceiptLocked("semantics.compared", aID+"|"+bID, verdict)
	if err := s.repo.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"a":         aID,
		"b":         bID,
		"semanticA": keyA,
		"semanticB": keyB,
		"sameFact":  same,
		"verdict":   verdict,
	})
}

func (s *server) handleListCandidates(w http.ResponseWriter, _ *http.Request) {
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()
	out := make([]*Candidate, 0, len(s.repo.data.Candidates))
	for _, cand := range s.repo.data.Candidates {
		out = append(out, cand)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, out)
}

func (s *server) handleListConflicts(w http.ResponseWriter, _ *http.Request) {
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()
	out := make([]*Conflict, 0, len(s.repo.data.Conflicts))
	for _, c := range s.repo.data.Conflicts {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, out)
}

func (s *server) handleListReceipts(w http.ResponseWriter, _ *http.Request) {
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()
	out := make([]*Receipt, 0, len(s.repo.data.Receipts))
	for _, rc := range s.repo.data.Receipts {
		out = append(out, rc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, out)
}
