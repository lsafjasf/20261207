package tracechain

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
)

// NewServeMux exposes the rebuilt timeline as a small standard-library HTTP
// service. All responses are derived from the same deterministic Report used
// to write the JSON/text artefacts.
func NewServeMux(report *Report) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSONHTTP(w, http.StatusOK, map[string]any{"status": "ok", "spans": report.Summary.Counts.Spans})
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSONHTTP(w, http.StatusOK, map[string]any{"status": "ok", "spans": report.Summary.Counts.Spans})
	})

	mux.HandleFunc("GET /api/summary", func(w http.ResponseWriter, r *http.Request) {
		writeJSONHTTP(w, http.StatusOK, report.Summary)
	})
	mux.HandleFunc("GET /api/replay/steps", func(w http.ResponseWriter, r *http.Request) {
		writeJSONHTTP(w, http.StatusOK, report.Replay)
	})
	mux.HandleFunc("GET /api/anomalies", func(w http.ResponseWriter, r *http.Request) {
		writeJSONHTTP(w, http.StatusOK, report.Anomalies)
	})
	mux.HandleFunc("GET /api/identifiers", func(w http.ResponseWriter, r *http.Request) {
		writeJSONHTTP(w, http.StatusOK, report.Identifiers)
	})

	mux.HandleFunc("GET /api/traces/{traceId}/timeline", func(w http.ResponseWriter, r *http.Request) {
		rawID := r.PathValue("traceId")
		canon := CanonicalID(rawID)
		for _, tr := range report.Summary.Traces {
			if tr.TraceID == canon || tr.RawTraceID == rawID {
				section := strings.Join(renderTraceSection(tr, report.Summary), "\n") + "\n"
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				_, _ = w.Write([]byte(section))
				return
			}
		}
		writeJSONHTTP(w, http.StatusNotFound, map[string]any{"error": "trace not found", "traceId": rawID})
	})

	mux.HandleFunc("GET /api/traces/{traceId}", func(w http.ResponseWriter, r *http.Request) {
		rawID := r.PathValue("traceId")
		canon := CanonicalID(rawID)
		for _, tr := range report.Summary.Traces {
			if tr.TraceID == canon || tr.RawTraceID == rawID {
				writeJSONHTTP(w, http.StatusOK, tr)
				return
			}
		}
		writeJSONHTTP(w, http.StatusNotFound, map[string]any{"error": "trace not found", "traceId": rawID})
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("tracechain: distributed trace timeline service\n" +
			"endpoints: /healthz /api/summary /api/replay/steps /api/anomalies /api/identifiers " +
			"/api/traces/{traceId}/timeline\n"))
	})

	return logging(mux)
}

func writeJSONHTTP(w http.ResponseWriter, status int, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		http.Error(w, "internal encode error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(data, '\n'))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}
