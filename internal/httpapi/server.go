// Package httpapi exposes the OCR correction engine over HTTP using only the
// Go 1.24 standard library (method+pattern routing, no third-party router).
package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"ocrfix/internal/confusable"
	"ocrfix/internal/engine"
)

const maxBodyBytes = 1 << 20

// Server wires the engine to HTTP handlers.
type Server struct {
	eng    *engine.Engine
	conf   *confusable.Mock
	logger *slog.Logger
}

// New builds the API server.
func New(eng *engine.Engine, conf *confusable.Mock, logger *slog.Logger) *Server {
	return &Server{eng: eng, conf: conf, logger: logger}
}

// Routes registers every endpoint on the Go 1.22+ enhanced ServeMux.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)

	mux.HandleFunc("POST /documents", s.createDocument)
	mux.HandleFunc("GET /documents", s.listDocuments)
	mux.HandleFunc("GET /documents/{docID}", s.getDocument)
	mux.HandleFunc("POST /documents/{docID}/fragments", s.addFragment)

	mux.HandleFunc("POST /documents/{docID}/corrections", s.applyCorrection)
	mux.HandleFunc("POST /documents/{docID}/corrections/batch", s.applyBatch)
	mux.HandleFunc("POST /documents/{docID}/locks", s.createLock)
	mux.HandleFunc("GET /documents/{docID}/locks", s.listLocks)
	mux.HandleFunc("DELETE /documents/{docID}/locks/{fragmentID}/{offset}", s.deleteLock)

	mux.HandleFunc("POST /documents/{docID}/derived", s.registerDerived)
	mux.HandleFunc("GET /documents/{docID}/derived", s.listDerived)
	mux.HandleFunc("GET /documents/{docID}/derived/{derivedID}", s.getDerived)
	mux.HandleFunc("POST /documents/{docID}/derived/{derivedID}/recompute", s.recomputeOne)
	mux.HandleFunc("POST /documents/{docID}/recompute", s.recomputeAll)

	mux.HandleFunc("GET /archive/history", s.history)
	mux.HandleFunc("GET /archive/retries", s.retries)
	mux.HandleFunc("GET /confusable/{char}", s.confusable)

	return s.recoverPanic(s.logRequests(mux))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// statusFor maps engine sentinel errors to HTTP status codes.
func statusFor(err error) int {
	switch {
	case errors.Is(err, engine.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, engine.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, engine.ErrLocked):
		return http.StatusLocked
	case errors.Is(err, engine.ErrValidation), errors.Is(err, engine.ErrRange),
		errors.Is(err, engine.ErrUnchanged):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}
