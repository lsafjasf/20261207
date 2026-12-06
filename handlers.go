package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"
)

type server struct {
	repo       *repository
	adminToken string
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// requirePermission 保护允许对照语义的入口。
func (s *server) requirePermission(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Admin-Token") != s.adminToken {
			writeError(w, http.StatusForbidden, "缺少对照语义所需的权限")
			return
		}
		next(w, r)
	}
}

type createMemoryRequest struct {
	Text string `json:"text"`
	Lang string `json:"lang"`
}

// handleCreateMemory 保留原句、来源语言和确认时间；从本地 mock 取多语言
// 同义表达：高置信直接合并为译法版本，低置信只生成候选。
func (s *server) handleCreateMemory(w http.ResponseWriter, r *http.Request) {
	var req createMemoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Text == "" || req.Lang == "" {
		writeError(w, http.StatusBadRequest, "需要 text 与 lang 字段")
		return
	}
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()

	now := time.Now().UTC()
	mem := &Memory{
		ID:           newID("mem"),
		OriginalText: req.Text,
		SourceLang:   req.Lang,
		ConfirmedAt:  now,
		Translations: map[string]*Translation{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.repo.data.Memories[mem.ID] = mem
	s.repo.addReceiptLocked("memory.created", mem.ID,
		fmt.Sprintf("原句(%s): %s", req.Lang, req.Text))

	for _, syn := range mockSynonyms(req.Text, req.Lang) {
		if syn.Confidence >= mergeThreshold {
			tr := &Translation{
				ID:          newID("tr"),
				MemoryID:    mem.ID,
				Lang:        syn.Lang,
				Text:        syn.Text,
				SemanticKey: syn.SemanticKey,
				Version:     1,
				Confidence:  syn.Confidence,
				Source:      "mock",
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			mem.Translations[syn.Lang] = tr
			s.repo.recomputeReferencesLocked(tr)
			s.repo.addReceiptLocked("translation.merged", tr.ID,
				fmt.Sprintf("高置信(%.2f)合并 %s 译法", syn.Confidence, syn.Lang))
		} else {
			cand := &Candidate{
				ID:          newID("cand"),
				MemoryID:    mem.ID,
				Lang:        syn.Lang,
				Text:        syn.Text,
				SemanticKey: syn.SemanticKey,
				Confidence:  syn.Confidence,
				Status:      "pending",
				CreatedAt:   now,
			}
			s.repo.data.Candidates[cand.ID] = cand
			s.repo.addReceiptLocked("candidate.generated", cand.ID,
				fmt.Sprintf("低置信(%.2f)候选待人工确认: %s", syn.Confidence, syn.Lang))
		}
	}
	// 新记忆加入后，既有译法的引用关系可能变化，统一重算。
	s.repo.recomputeAllReferencesLocked()
	if err := s.repo.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, mem)
}

func (s *server) handleListMemories(w http.ResponseWriter, _ *http.Request) {
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()
	out := make([]*Memory, 0, len(s.repo.data.Memories))
	for _, mem := range s.repo.data.Memories {
		out = append(out, mem)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, out)
}

var errNotFound = errors.New("not found")

func (s *server) findCandidate(id string) (*Candidate, error) {
	cand, ok := s.repo.data.Candidates[id]
	if !ok {
		return nil, errNotFound
	}
	return cand, nil
}

// handleConfirmCandidate 用户确认低置信候选后才合并进记忆。
func (s *server) handleConfirmCandidate(w http.ResponseWriter, r *http.Request) {
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()
	cand, err := s.findCandidate(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "候选不存在")
		return
	}
	if cand.Status != "pending" {
		writeError(w, http.StatusConflict, "候选已被处理")
		return
	}
	mem, ok := s.repo.data.Memories[cand.MemoryID]
	if !ok {
		writeError(w, http.StatusNotFound, "候选所属记忆不存在")
		return
	}
	now := time.Now().UTC()
	cand.Status = "confirmed"
	cand.DecidedAt = &now
	tr := &Translation{
		ID:          newID("tr"),
		MemoryID:    mem.ID,
		Lang:        cand.Lang,
		Text:        cand.Text,
		SemanticKey: cand.SemanticKey,
		Version:     1,
		Confidence:  cand.Confidence,
		Source:      "human",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	mem.Translations[cand.Lang] = tr
	mem.UpdatedAt = now
	s.repo.recomputeReferencesLocked(tr)
	s.repo.addReceiptLocked("candidate.confirmed", cand.ID,
		fmt.Sprintf("人工确认后合并 %s 译法到记忆 %s", cand.Lang, mem.ID))
	if err := s.repo.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tr)
}

func (s *server) handleRejectCandidate(w http.ResponseWriter, r *http.Request) {
	s.repo.mu.Lock()
	defer s.repo.mu.Unlock()
	cand, err := s.findCandidate(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "候选不存在")
		return
	}
	if cand.Status != "pending" {
		writeError(w, http.StatusConflict, "候选已被处理")
		return
	}
	now := time.Now().UTC()
	cand.Status = "rejected"
	cand.DecidedAt = &now
	s.repo.addReceiptLocked("candidate.rejected", cand.ID, "人工拒绝低置信候选")
	if err := s.repo.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cand)
}
