package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type server struct {
	store    *Store
	detector MockDetector
}

func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSONResponse(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func (srv *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/drawings", srv.createDrawing)
	mux.HandleFunc("POST /api/drawings/{id}/replace", srv.replaceDrawing)
	mux.HandleFunc("POST /api/drawings/{id}/recognize", srv.recognize)
	mux.HandleFunc("GET /api/detections", srv.listDetections)
	mux.HandleFunc("POST /api/batches", srv.createBatch)
	mux.HandleFunc("GET /api/batches/{id}", srv.getBatch)
	mux.HandleFunc("POST /api/batches/{id}/items/{detId}/confirm", srv.confirmItem)
	mux.HandleFunc("POST /api/batches/{id}/items/{detId}/correct", srv.correctItem)
	mux.HandleFunc("POST /api/legend/manual", srv.addManualLegend)
	mux.HandleFunc("GET /api/legend", srv.getLegend)
	mux.HandleFunc("GET /api/legend/parsed", srv.getParsedLegend)
	mux.HandleFunc("POST /api/legend/merge", srv.mergeLegend)
	mux.HandleFunc("POST /api/export", srv.export)
	mux.HandleFunc("GET /api/runs", srv.listRuns)
	mux.HandleFunc("GET /api/styles", srv.listStyles)
	return mux
}

func (srv *server) createDrawing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &req) {
		return
	}
	writeJSONResponse(w, http.StatusCreated, srv.store.CreateDrawing(req.Name))
}

func (srv *server) replaceDrawing(w http.ResponseWriter, r *http.Request) {
	d, err := srv.store.ReplaceDrawing(r.PathValue("id"))
	if errors.Is(err, ErrDrawingNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, d)
}

func (srv *server) recognize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Style string `json:"style"`
		Count int    `json:"count"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Count <= 0 {
		req.Count = 12
	}
	valid := false
	for _, st := range MockStyles {
		if st == req.Style {
			valid = true
		}
	}
	if !valid {
		writeErr(w, http.StatusBadRequest, errors.New("unknown style, want one of: "+strings.Join(MockStyles, ", ")))
		return
	}
	d, ok := srv.store.GetDrawing(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, ErrDrawingNotFound)
		return
	}
	dets := srv.detector.Detect(d.ID, d.Version, req.Style, req.Count)
	writeJSONResponse(w, http.StatusOK, srv.store.AddDetections(dets))
}

func (srv *server) listDetections(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, srv.store.ListDetections(r.URL.Query().Get("drawingId")))
}

func (srv *server) createBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DetectionIDs []string `json:"detectionIds"`
	}
	if !decode(w, r, &req) {
		return
	}
	b, err := srv.store.CreateBatch(req.DetectionIDs)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSONResponse(w, http.StatusCreated, b)
}

func (srv *server) getBatch(w http.ResponseWriter, r *http.Request) {
	b, ok := srv.store.GetBatch(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, ErrBatchNotFound)
		return
	}
	writeJSONResponse(w, http.StatusOK, b)
}

func (srv *server) confirmItem(w http.ResponseWriter, r *http.Request) {
	b, err := srv.store.ConfirmItem(r.PathValue("id"), r.PathValue("detId"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, b)
}

func (srv *server) correctItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Category Category `json:"category"`
	}
	if !decode(w, r, &req) {
		return
	}
	b, err := srv.store.CorrectItem(r.PathValue("id"), r.PathValue("detId"), req.Category)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, b)
}

func (srv *server) addManualLegend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Entries []LegendEntry `json:"entries"`
	}
	if !decode(w, r, &req) {
		return
	}
	writeJSONResponse(w, http.StatusOK, srv.store.AddManualLegend(req.Entries))
}

func (srv *server) getLegend(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, srv.store.Legend())
}

func (srv *server) getParsedLegend(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, srv.store.ParsedLegend())
}

func (srv *server) mergeLegend(w http.ResponseWriter, r *http.Request) {
	entries, err := srv.store.MergeLegend()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, entries)
}

func (srv *server) export(w http.ResponseWriter, r *http.Request) {
	run, err := srv.store.Export()
	if errors.Is(err, ErrExportBlocked) {
		writeJSONResponse(w, http.StatusConflict, run)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSONResponse(w, http.StatusOK, run)
}

func (srv *server) listRuns(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, srv.store.Runs())
}

func (srv *server) listStyles(w http.ResponseWriter, r *http.Request) {
	writeJSONResponse(w, http.StatusOK, MockStyles)
}
