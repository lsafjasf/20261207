package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

type api struct {
	svc *Service
	st  *Store
}

func (a *api) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.healthz)
	mux.HandleFunc("POST /sessions", a.createSession)
	mux.HandleFunc("GET /sessions/{id}", a.getSession)
	mux.HandleFunc("POST /sessions/{id}/cells/{row}/{col}/confirm", a.confirmCell)
	mux.HandleFunc("POST /sessions/{id}/reshoot", a.reshoot)
	mux.HandleFunc("POST /leases", a.grantLease)
	return mux
}

func (a *api) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *api) createSession(w http.ResponseWriter, r *http.Request) {
	var req CreateSessionRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	sess, err := a.svc.CreateSession(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, sess)
}

func (a *api) getSession(w http.ResponseWriter, r *http.Request) {
	sess, err := a.st.Session(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (a *api) confirmCell(w http.ResponseWriter, r *http.Request) {
	row, err1 := strconv.Atoi(r.PathValue("row"))
	col, err2 := strconv.Atoi(r.PathValue("col"))
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, errors.New("cell: row and col must be integers"))
		return
	}
	cell, err := a.svc.ConfirmCell(r.PathValue("id"), row, col)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, cell)
}

func (a *api) reshoot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LeaseToken string `json:"lease_token"`
		CaptureOptions
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	token := req.LeaseToken
	if token == "" {
		token = r.Header.Get("X-Lease-Token")
	}
	sess, err := a.svc.Reshoot(r.PathValue("id"), token, req.CaptureOptions)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (a *api) grantLease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Resource string `json:"resource"`
		Owner    string `json:"owner"`
		TTLMs    int64  `json:"ttl_ms"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Owner == "" {
		req.Owner = "anonymous"
	}
	if _, err := a.st.Session(req.Resource); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	lease, err := a.st.GrantLease(req.Resource, req.Owner, req.TTLMs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, lease)
}

func decodeBody(r *http.Request, v any) error {
	if r.Body == nil || r.ContentLength == 0 {
		return nil
	}
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, errSessionNotFnd), errors.Is(err, errCellNotFound):
		return http.StatusNotFound
	case errors.Is(err, errLeaseNotFound), errors.Is(err, errLeaseExpired),
		errors.Is(err, errLeaseResource):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
