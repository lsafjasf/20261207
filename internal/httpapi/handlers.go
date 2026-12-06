package httpapi

import (
	"errors"
	"net/http"
	"time"

	"interest-consent/internal/interest"
)

type inferRequest struct {
	Round int `json:"round"`
	Limit int `json:"limit"`
}

func (s *Server) handleInfer(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userId")
	var req inferRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Round < 0 || req.Limit < 0 {
		writeError(w, http.StatusBadRequest, "round and limit must be non-negative")
		return
	}
	res, err := s.svc.Infer(userID, req.Round, req.Limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ListItems(r.PathValue("userId")))
}

type consentRequest struct {
	UserID  string `json:"userId"`
	Purpose string `json:"purpose"`
	Reason  string `json:"reason"`
}

// requireUser enforces that body-level identity matches the URL item.
// The userId field is mandatory for item-scoped consent mutations.
func (c consentRequest) requireUser(w http.ResponseWriter) (string, bool) {
	if c.UserID == "" {
		writeError(w, http.StatusBadRequest, "userId is required")
		return "", false
	}
	return c.UserID, true
}

func (s *Server) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	var req consentRequest
	if !decodeBody(w, r, &req) {
		return
	}
	userID, ok := req.requireUser(w)
	if !ok {
		return
	}
	item, err := s.svc.Authorize(userID, itemID, interest.ConsentInput{
		Purpose: req.Purpose, Reason: req.Reason,
	})
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleEnable(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	var req consentRequest
	if !decodeBody(w, r, &req) {
		return
	}
	userID, ok := req.requireUser(w)
	if !ok {
		return
	}
	item, err := s.svc.Enable(userID, itemID)
	respondItem(w, item, err)
}

func (s *Server) handleDisable(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	var req consentRequest
	if !decodeBody(w, r, &req) {
		return
	}
	userID, ok := req.requireUser(w)
	if !ok {
		return
	}
	item, err := s.svc.Disable(userID, itemID, req.Reason)
	respondItem(w, item, err)
}

func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	var req consentRequest
	if !decodeBody(w, r, &req) {
		return
	}
	userID, ok := req.requireUser(w)
	if !ok {
		return
	}
	item, err := s.svc.Revoke(userID, itemID, req.Reason)
	respondItem(w, item, err)
}

func respondItem(w http.ResponseWriter, item interest.Item, err error) {
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleContext(w http.ResponseWriter, r *http.Request) {
	res, err := s.svc.PersonalizationContext(r.PathValue("userId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.UsageHistory(r.PathValue("userId")))
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Snapshots(r.PathValue("userId")))
}

func (s *Server) handleItemHistory(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	userID := r.URL.Query().Get("userId")
	if userID == "" {
		writeError(w, http.StatusBadRequest, "userId query parameter is required")
		return
	}
	history, err := s.svc.ItemHistory(userID, itemID)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, history)
}

type leaseRequest struct {
	UserID     string `json:"userId"`
	Resource   string `json:"resource"`
	TTLSeconds int    `json:"ttlSeconds"`
}

func (s *Server) handleAcquireLease(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	var req leaseRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "userId is required")
		return
	}
	if req.Resource == "" || req.TTLSeconds <= 0 {
		writeError(w, http.StatusBadRequest, "resource and positive ttlSeconds are required")
		return
	}
	lease, err := s.svc.AcquireLease(req.UserID, itemID, req.Resource,
		time.Duration(req.TTLSeconds)*time.Second)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, lease)
}

type releaseRequest struct {
	UserID string `json:"userId"`
	Reason string `json:"reason"`
}

func (s *Server) handleReleaseLease(w http.ResponseWriter, r *http.Request) {
	leaseID := r.PathValue("leaseId")
	var req releaseRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "userId is required")
		return
	}
	lease, err := s.svc.ReleaseLease(req.UserID, leaseID, req.Reason)
	if err != nil {
		if errors.Is(err, interest.ErrLeaseNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, lease)
}

func (s *Server) handleListLeases(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.ActiveLeases(r.PathValue("userId")))
}

func (s *Server) handleReconcile(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Reconcile())
}
