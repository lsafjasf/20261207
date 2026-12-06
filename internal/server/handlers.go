package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"flaky-evidence/internal/archive"
	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
)

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		writeError(w, http.StatusNotFound, fmt.Errorf("unknown path %s", r.URL.Path))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "flaky-evidence",
		"version": model.SchemaVersion,
		"archive": s.root,
		"endpoints": []string{
			"GET /healthz",
			"GET /api/campaigns",
			"GET /api/campaigns/{id}",
			"GET /api/campaigns/{id}/attempts",
			"GET /api/campaigns/{id}/attempts/{n}",
			"GET /api/campaigns/{id}/fluctuation",
			"GET /api/campaigns/{id}/repro",
			"GET /api/campaigns/{id}/dispositions",
			"POST /api/campaigns/{id}/dispositions",
			"POST /api/campaigns",
			"GET /api/verify",
		},
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                  true,
		"service":             "flaky-evidence",
		"archive_root":        s.root,
		"current_fingerprint": s.version().Fingerprint,
		"checked_at":          s.now().UTC(),
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	idx, err := archive.LoadIndex(s.root)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"index":               idx,
		"current_fingerprint": s.version().Fingerprint,
		"generated_at":        s.now().UTC(),
	})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	v, err := archive.Verify(s.root)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleCampaignList(w http.ResponseWriter, r *http.Request) {
	idx, err := archive.LoadIndex(s.root)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	current := s.version()
	views := make([]any, 0, len(idx.Campaigns))
	staleCount := 0
	for _, entry := range idx.Campaigns {
		c, err := archive.LoadCampaign(s.root, entry.ID)
		if err != nil {
			continue
		}
		fresh := engine.Freshness(c, current)
		if fresh.Stale {
			staleCount++
		}
		m, _ := toMap(entry)
		m["stale"] = fresh.Stale
		m["effective_status"] = fresh.EffectiveStatus
		m["freshness"] = fresh
		m["signals"] = c.Fluctuation.Signals
		m["cause_counts"] = c.Fluctuation.CauseCounts
		views = append(views, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"campaigns":           views,
		"count":               len(views),
		"stale_count":         staleCount,
		"current_fingerprint": current.Fingerprint,
	})
}

func (s *Server) handleCampaign(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCampaign(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, campaignView(c, s.version()))
}

func (s *Server) handleAttempts(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCampaign(w, r)
	if !ok {
		return
	}
	fresh := engine.Freshness(c, s.version())
	writeJSON(w, http.StatusOK, map[string]any{
		"campaign_id": c.ID,
		"count":       len(c.Attempts),
		"passed":      c.Fluctuation.Passed,
		"failed":      c.Fluctuation.Failed,
		"attempts":    c.Attempts,
		"stale":       fresh.Stale,
		"freshness":   fresh,
	})
}

func (s *Server) handleAttempt(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCampaign(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid attempt index"))
		return
	}
	var found *model.Attempt
	for i := range c.Attempts {
		if c.Attempts[i].Index == n {
			found = &c.Attempts[i]
			break
		}
	}
	if found == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("attempt %d not found", n))
		return
	}
	fresh := engine.Freshness(c, s.version())
	writeJSON(w, http.StatusOK, map[string]any{
		"campaign_id": c.ID,
		"attempt":     found,
		"stale":       fresh.Stale,
		"freshness":   fresh,
	})
}

func (s *Server) handleFluctuation(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCampaign(w, r)
	if !ok {
		return
	}
	fresh := engine.Freshness(c, s.version())
	writeJSON(w, http.StatusOK, map[string]any{
		"campaign_id": c.ID,
		"verdict":     c.Verdict,
		"fluctuation": c.Fluctuation,
		"stale":       fresh.Stale,
		"freshness":   fresh,
	})
}

func (s *Server) handleRepro(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCampaign(w, r)
	if !ok {
		return
	}
	failure := engine.MinimalFailure(c)
	if failure == nil || failure.Repro == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("campaign has no failed attempt reproduction"))
		return
	}
	fresh := engine.Freshness(c, s.version())
	writeJSON(w, http.StatusOK, map[string]any{
		"campaign_id":   c.ID,
		"attempt_index": failure.Index,
		"reproduction":  failure.Repro,
		"stale":         fresh.Stale,
		"freshness":     fresh,
	})
}

func (s *Server) handleDispositions(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCampaign(w, r)
	if !ok {
		return
	}
	ds, err := archive.LoadDispositions(s.root, c.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"campaign_id":    c.ID,
		"dispositions":   ds,
		"count":          len(ds),
		"handling_state": engine.EffectiveHandlingState(c, ds),
		"auto_verdict":   c.Verdict,
		"auto_pass":      c.AutoPass,
	})
}

func (s *Server) loadCampaign(w http.ResponseWriter, r *http.Request) (*model.Campaign, bool) {
	id := r.PathValue("id")
	c, err := archive.LoadCampaign(s.root, id)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("campaign %s not found", id))
		return nil, false
	}
	return c, true
}

func toMap(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func campaignView(c *model.Campaign, current model.CodeVersion) map[string]any {
	m, _ := toMap(c)
	fresh := engine.Freshness(c, current)
	m["freshness"] = fresh
	m["stale"] = fresh.Stale
	m["effective_status"] = fresh.EffectiveStatus
	if fresh.Stale {
		m["auto_pass"] = false
		m["requires_manual_review"] = true
	}
	if failure := engine.MinimalFailure(c); failure != nil && failure.Repro != nil {
		m["minimal_reproduction"] = failure.Repro
		m["minimal_reproduction_attempt"] = failure.Index
	}
	return m
}

func (s *Server) handleRunCampaign(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusNotImplemented, fmt.Errorf("campaign runner is not configured"))
		return
	}
	var req model.CampaignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("decode campaign request: %w", err))
		return
	}
	c, err := s.runner.Rebind(s.version()).Run(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	receipt, err := archive.SaveCampaign(s.root, c)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"campaign": campaignView(c, s.version()),
		"receipt":  receipt,
	})
}

type dispositionRequest struct {
	Decision string `json:"decision"`
	Actor    string `json:"actor"`
	Reason   string `json:"reason"`
}

func (s *Server) handleRecordDisposition(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadCampaign(w, r)
	if !ok {
		return
	}
	fresh := engine.Freshness(c, s.version())
	if fresh.Stale {
		writeError(w, http.StatusConflict, fmt.Errorf("campaign conclusion is expired: %s", fresh.Reason))
		return
	}
	var req dispositionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("decode disposition: %w", err))
		return
	}
	digest, err := archive.CampaignDigest(s.root, c.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	d, err := engine.RecordDisposition(c, req.Decision, req.Actor, req.Reason, digest, s.now())
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	ds, err := archive.LoadDispositions(s.root, c.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	ds = append(ds, *d)
	if err := archive.SaveDispositions(s.root, c.ID, ds); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := archive.SetIndexHandlingState(s.root, c.ID, d.HandlingState); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"disposition":    d,
		"handling_state": d.HandlingState,
		"auto_verdict":   c.Verdict,
	})
}
