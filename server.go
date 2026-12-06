package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Server wires the index, store and staged submissions over HTTP.
type Server struct {
	ix    *Index
	store *Store
	runID string
	mu    sync.Mutex
	subs  map[string]*Submission
}

func NewServer(ix *Index, store *Store, runID string) *Server {
	s := &Server{ix: ix, store: store, runID: runID, subs: map[string]*Submission{}}
	return s
}

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /search", s.handleSearch)
	mux.HandleFunc("POST /files/index", s.handleIndexFile)
	mux.HandleFunc("POST /files/rename", s.handleRename)
	mux.HandleFunc("POST /submissions", s.handleCreateSubmission)
	mux.HandleFunc("GET /submissions/{id}", s.handleGetSubmission)
	mux.HandleFunc("POST /submissions/{id}/advance", s.handleAdvance)
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// handleSearch returns citable snippets only — file, lines, content —
// never synthesized explanations.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q == "" {
		writeErr(w, http.StatusBadRequest, "missing q")
		return
	}
	lang := r.URL.Query().Get("lang")
	hits := s.ix.Search(q, lang, 0)
	snap, err := s.store.SaveSnapshot(q, lang, hits)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

type indexRequest struct {
	Repo    string `json:"repo"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (s *Server) handleIndexFile(w http.ResponseWriter, r *http.Request) {
	var req indexRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	stale, snippets := s.ix.IndexFile(req.Repo, req.Path, req.Content)
	if stale != nil {
		if err := s.store.SaveStale(stale); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"stale": stale, "snippets": snippets, "runId": s.runID,
	})
}

type renameRequest struct {
	Repo    string `json:"repo"`
	OldPath string `json:"oldPath"`
	NewPath string `json:"newPath"`
}

func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	var req renameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	n := s.ix.RenameFile(req.Repo, req.OldPath, req.NewPath)
	if n == 0 {
		writeErr(w, http.StatusNotFound, "no snippets for old path")
		return
	}
	s.store.SaveReceipt("rename",
		fmt.Sprintf("%s -> %s (%d snippets, symbols kept)", req.OldPath, req.NewPath, n))
	writeJSON(w, http.StatusOK, map[string]any{"moved": n, "runId": s.runID})
}

type submissionRequest struct {
	Query string `json:"query"`
}

// handleCreateSubmission opens a staged entry and runs stage 1: search.
func (s *Server) handleCreateSubmission(w http.ResponseWriter, r *http.Request) {
	var req submissionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Query == "" {
		writeErr(w, http.StatusBadRequest, "query required")
		return
	}
	s.mu.Lock()
	sub := &Submission{
		ID:    fmt.Sprintf("sub-%s-%06d", s.runID, len(s.subs)+1),
		Query: req.Query, RunID: s.runID, CreatedAt: time.Now().UTC(),
	}
	s.subs[sub.ID] = sub
	s.mu.Unlock()
	s.runSearchStage(sub)
	if err := s.store.SaveSubmission(sub); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.SaveReceipt("submission", "created "+sub.ID+" query="+req.Query)
	writeJSON(w, http.StatusCreated, sub)
}

func (s *Server) runSearchStage(sub *Submission) {
	sub.Hits = s.ix.Search(sub.Query, "", 0)
	sub.Stage = "searched"
	sub.Status = "awaiting definition step"
}

func (s *Server) handleGetSubmission(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	sub, ok := s.subs[r.PathValue("id")]
	s.mu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown submission")
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

// handleAdvance executes the next stage: definition, then callers.
func (s *Server) handleAdvance(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	sub, ok := s.subs[r.PathValue("id")]
	s.mu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown submission")
		return
	}
	switch sub.Stage {
	case "searched":
		if len(sub.Hits) == 0 {
			writeErr(w, http.StatusConflict, "no hits to resolve")
			return
		}
		sub.Definition = s.ix.Definition(sub.Hits[0].Snippet.SymbolID)
		sub.Stage = "defined"
		sub.Status = "awaiting callers step"
	case "defined":
		sub.Callers = s.ix.Callers(sub.Hits[0].Snippet.SymbolID)
		sub.Stage = "called"
		sub.Status = "done"
	default:
		writeErr(w, http.StatusConflict, "submission already complete")
		return
	}
	if err := s.store.SaveSubmission(sub); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.SaveReceipt("advance", sub.ID+" -> "+sub.Stage)
	writeJSON(w, http.StatusOK, sub)
}

func (s *Server) handler() http.Handler { return s.routes() }
