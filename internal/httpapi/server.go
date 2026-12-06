package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"rendercheck/internal/rendercheck"
)

type Server struct {
	engine *rendercheck.Engine
	logger *log.Logger
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func New(engine *rendercheck.Engine, logger *log.Logger) http.Handler {
	if logger == nil {
		logger = log.Default()
	}
	server := &Server{engine: engine, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", server.health)
	mux.HandleFunc("GET /api/v1/state", server.state)
	mux.HandleFunc("GET /api/v1/config", server.config)
	mux.HandleFunc("GET /api/v1/components", server.components)
	mux.HandleFunc("GET /api/v1/devices", server.devices)
	mux.HandleFunc("GET /api/v1/runs", server.runs)
	mux.HandleFunc("GET /api/v1/results", server.results)
	mux.HandleFunc("GET /api/v1/snapshots", server.snapshots)
	mux.HandleFunc("GET /api/v1/snapshots/{id}", server.snapshot)
	mux.HandleFunc("POST /api/v1/runs", server.createRun)
	mux.HandleFunc("POST /api/v1/results/{id}/confirm", server.confirmResult)
	mux.HandleFunc("POST /api/v1/config/changes", server.changeConfig)
	mux.HandleFunc("POST /api/v1/devices/{id}/offline", server.offlineDevice)
	mux.HandleFunc("POST /api/v1/devices/{id}/sync", server.syncDevice)
	mux.HandleFunc("GET /mock", server.mockIndex)
	mux.HandleFunc("GET /mock/", server.mockIndex)
	mux.HandleFunc("GET /mock/desktop", server.mockDevice)
	mux.HandleFunc("GET /mock/mobile", server.mockDevice)
	mux.HandleFunc("GET /mock/screenshots/{device}/{component}", server.screenshot)
	mux.HandleFunc("GET /", server.dashboard)
	return recoverMiddleware(logger, mux)
}

func (s *Server) health(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC(),
	})
}

func (s *Server) state(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.engine.State())
}

func (s *Server) config(writer http.ResponseWriter, request *http.Request) {
	state := s.engine.State()
	writeJSON(writer, http.StatusOK, state.Expected)
}

func (s *Server) components(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.engine.State().Components)
}

func (s *Server) devices(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.engine.State().Devices)
}

func (s *Server) runs(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.engine.State().Runs)
}

func (s *Server) results(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, s.engine.State().Results)
}

func (s *Server) snapshots(writer http.ResponseWriter, request *http.Request) {
	items, err := s.engine.Snapshots()
	if err != nil {
		s.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, items)
}

func (s *Server) snapshot(writer http.ResponseWriter, request *http.Request) {
	raw, err := s.engine.Snapshot(request.PathValue("id"))
	if err != nil {
		s.writeError(writer, err)
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(raw)
}

func (s *Server) createRun(writer http.ResponseWriter, request *http.Request) {
	var body rendercheck.CreateRunRequest
	if err := decodeJSON(request, &body); err != nil {
		s.writeError(writer, err)
		return
	}
	outcome, err := s.engine.CreateRun(body)
	if err != nil {
		s.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, outcome)
}

func (s *Server) confirmResult(writer http.ResponseWriter, request *http.Request) {
	var body rendercheck.ConfirmRequest
	if err := decodeJSON(request, &body); err != nil {
		s.writeError(writer, err)
		return
	}
	result, err := s.engine.ConfirmResult(request.PathValue("id"), body)
	if err != nil {
		s.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, result)
}

func (s *Server) changeConfig(writer http.ResponseWriter, request *http.Request) {
	var body rendercheck.ConfigChangeRequest
	if err := decodeJSON(request, &body); err != nil {
		s.writeError(writer, err)
		return
	}
	outcome, err := s.engine.ChangeConfig(body)
	if err != nil {
		s.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, outcome)
}

func (s *Server) offlineDevice(writer http.ResponseWriter, request *http.Request) {
	var body rendercheck.DeviceActionRequest
	if err := decodeJSON(request, &body); err != nil {
		s.writeError(writer, err)
		return
	}
	device, err := s.engine.SetDeviceOffline(request.PathValue("id"), body)
	if err != nil {
		s.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, device)
}

func (s *Server) syncDevice(writer http.ResponseWriter, request *http.Request) {
	var body rendercheck.DeviceActionRequest
	if err := decodeJSON(request, &body); err != nil {
		s.writeError(writer, err)
		return
	}
	outcome, err := s.engine.SyncDevice(request.PathValue("id"), body)
	if err != nil {
		s.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, outcome)
}

func (s *Server) writeError(writer http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	switch {
	case errors.Is(err, rendercheck.ErrInvalid):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, rendercheck.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, rendercheck.ErrConflict):
		status, code = http.StatusConflict, "conflict"
	}
	var body errorBody
	body.Error.Code = code
	body.Error.Message = err.Error()
	if status >= 500 {
		s.logger.Printf("api error: %v", err)
		body.Error.Message = "internal server error"
	}
	writeJSON(writer, status, body)
}

func decodeJSON(request *http.Request, target any) error {
	defer request.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(request.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("%w: %v", rendercheck.ErrInvalid, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("%w: request must contain one JSON object", rendercheck.ErrInvalid)
	}
	return nil
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func recoverMiddleware(logger *log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Printf("panic serving %s: %v", request.URL.Path, recovered)
				writeJSON(writer, http.StatusInternalServerError, map[string]string{
					"error": "internal server error",
				})
			}
		}()
		next.ServeHTTP(writer, request)
	})
}
