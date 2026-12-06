package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"changenotes/internal/domain"
	"changenotes/internal/service"
)

func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	var req service.WithdrawRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, err)
		return
	}
	res, err := s.svc.Withdraw(req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListWithdrawals(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"withdrawals": s.svc.ListWithdrawals()})
}

func (s *Server) handleRevokeRollback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
		Actor  string `json:"actor"`
	}
	decodeOptionalBody(r, &body)
	detail, err := s.svc.RevokeRollback(r.PathValue("id"), body.Reason, body.Actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleListRollbacks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"rollbacks": s.svc.ListRollbacks()})
}

func (s *Server) handleGetRollback(w http.ResponseWriter, r *http.Request) {
	detail, err := s.svc.GetRollback(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleListIncidents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"incidents": s.svc.ListIncidents()})
}

func (s *Server) handleGetIncident(w http.ResponseWriter, r *http.Request) {
	in, err := s.svc.GetIncident(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (s *Server) handleListCommits(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"commits": s.svc.ListCommits()})
}

func (s *Server) handleListSnapshots(w http.ResponseWriter, r *http.Request) {
	s.svc.Store().RLock()
	snaps := s.svc.Store().State().Snapshots
	out := make([]domain.PublishedSnapshot, 0, len(snaps))
	for _, sn := range snaps {
		out = append(out, *cloneSnapshot(sn))
	}
	s.svc.Store().RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": out})
}

func cloneSnapshot(in *domain.PublishedSnapshot) *domain.PublishedSnapshot {
	out := &domain.PublishedSnapshot{}
	data, _ := json.Marshal(in)
	_ = json.Unmarshal(data, out)
	return out
}

func (s *Server) handleConflictSummary(w http.ResponseWriter, r *http.Request) {
	version := r.URL.Query().Get("release")
	if version == "" {
		version = "v2.4.0"
	}
	summary, err := s.svc.ConflictSummary(version)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"events": s.svc.ListAudit()})
}

// decodeOptionalBody decodes a JSON body when present; an empty body is fine
// for action endpoints that only need path parameters.
func decodeOptionalBody(r *http.Request, dst any) {
	defer r.Body.Close()
	data, err := io.ReadAll(r.Body)
	if err != nil || len(data) == 0 {
		return
	}
	_ = json.Unmarshal(data, dst)
}
