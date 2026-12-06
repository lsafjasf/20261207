package server

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"whiteboardgraph/internal/extract"
	"whiteboardgraph/internal/models"
	"whiteboardgraph/internal/store"
)

// NewMux builds the REST API and serves the static web UI.
func NewMux(svc *Service, webDir string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/boards", func(w http.ResponseWriter, r *http.Request) {
		boards, err := svc.Store.List()
		writeJSON(w, r, http.StatusOK, boards, err)
	})
	mux.HandleFunc("POST /api/boards", func(w http.ResponseWriter, r *http.Request) {
		actor, ok := requireActor(w, r)
		if !ok {
			return
		}
		var body struct {
			Name string `json:"name"`
		}
		if !decodeBody(w, r, &body) {
			return
		}
		b, err := svc.Store.Create(actor, body.Name)
		writeJSON(w, r, http.StatusCreated, b, err)
	})
	mux.HandleFunc("GET /api/boards/{id}", func(w http.ResponseWriter, r *http.Request) {
		b, err := svc.Store.Get(r.PathValue("id"))
		writeJSON(w, r, http.StatusOK, b, err)
	})
	mux.HandleFunc("DELETE /api/boards/{id}", func(w http.ResponseWriter, r *http.Request) {
		actor, ok := requireActor(w, r)
		if !ok {
			return
		}
		err := svc.Store.Delete(actor, r.PathValue("id"))
		if err != nil {
			writeError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/boards/{id}/extract", svc.handleExtract)
	mux.HandleFunc("PATCH /api/boards/{id}/nodes/{nodeId}", svc.handleNodePatch)
	mux.HandleFunc("PATCH /api/boards/{id}/edges/{edgeId}", svc.handleEdgePatch)
	mux.HandleFunc("POST /api/boards/{id}/{kind}/{objId}/status", svc.handleStatus)

	if webDir != "" {
		mux.Handle("GET /", http.FileServer(http.Dir(webDir)))
	}
	return logRequests(mux)
}

func (s *Service) handleExtract(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireActor(w, r)
	if !ok {
		return
	}
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeJSON(w, r, 0, nil, errors.Join(store.ErrBadRequest, err))
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		writeJSON(w, r, 0, nil, errors.Join(store.ErrBadRequest, err))
		return
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, 16<<20))
	if err != nil {
		writeError(w, r, err)
		return
	}
	req := ExtractRequest{ImageName: header.Filename, ImageBytes: data}
	if mockJSON := r.FormValue("detections"); mockJSON != "" {
		var det extract.RawExtraction
		if err := json.Unmarshal([]byte(mockJSON), &det); err != nil {
			writeJSON(w, r, 0, nil, errors.Join(store.ErrBadRequest, err))
			return
		}
		req.Detections = &det
	}
	b, err := s.Extract(actor, r.PathValue("id"), req)
	writeJSON(w, r, http.StatusOK, b, err)
}

func (s *Service) handleNodePatch(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireActor(w, r)
	if !ok {
		return
	}
	var body struct {
		Op    string       `json:"op"`
		Point models.Point `json:"position"`
		Label string       `json:"label"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	id := r.PathValue("nodeId")
	var (
		b   *models.Board
		err error
	)
	switch body.Op {
	case "move":
		b, err = s.MoveNode(actor, r.PathValue("id"), id, body.Point)
	case "relabel":
		b, err = s.RelabelNode(actor, r.PathValue("id"), id, body.Label)
	default:
		err = errors.Join(store.ErrBadRequest, errors.New("op must be move or relabel"))
	}
	writeJSON(w, r, http.StatusOK, b, err)
}

func (s *Service) handleEdgePatch(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireActor(w, r)
	if !ok {
		return
	}
	var body struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	b, err := s.CorrectEdge(actor, r.PathValue("id"), r.PathValue("edgeId"), body.From, body.To)
	writeJSON(w, r, http.StatusOK, b, err)
}

func (s *Service) handleStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireActor(w, r)
	if !ok {
		return
	}
	var body struct {
		Status models.Status `json:"status"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	b, err := s.SetStatus(actor, r.PathValue("id"), r.PathValue("kind"),
		r.PathValue("objId"), body.Status)
	writeJSON(w, r, http.StatusOK, b, err)
}

func requireActor(w http.ResponseWriter, r *http.Request) (store.Actor, bool) {
	role, ok := store.ValidRole(r.Header.Get("X-User-Role"))
	if !ok {
		writeJSON(w, r, http.StatusBadRequest, nil,
			errors.New("missing or invalid X-User-Role (viewer|editor|reviewer|owner)"))
		return store.Actor{}, false
	}
	name := strings.TrimSpace(r.Header.Get("X-User-Name"))
	if name == "" {
		name = "anonymous"
	}
	return store.Actor{Name: name, Role: role}, true
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, r, errors.Join(store.ErrBadRequest, err))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		writeError(w, r, err)
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := AsStatusError(err)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s role=%s", r.Method, r.URL.Path, r.Header.Get("X-User-Role"))
		h.ServeHTTP(w, r)
	})
}
