package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"strings"
	"time"

	"memorysvc/memory"
)

type server struct {
	svc   *memory.Service
	clock *memory.MockClock // 非 nil 时允许本地回放时间
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "directory for JSON persistence")
	mockClock := flag.Bool("mock-clock", false, "use a mock clock for local time replay")
	flag.Parse()

	var clock memory.Clock = memory.RealClock{}
	var mc *memory.MockClock
	if *mockClock {
		mc = memory.NewMockClock(time.Now().UTC().Truncate(time.Second))
		clock = mc
	}
	svc, err := memory.NewService(clock, memory.NewStore(*dataDir))
	if err != nil {
		log.Fatalf("load store: %v", err)
	}
	s := &server{svc: svc, clock: mc}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /facts", s.addFact)
	mux.HandleFunc("GET /facts", s.listFacts)
	mux.HandleFunc("POST /facts/batch", s.batchGet)
	mux.HandleFunc("POST /answers", s.newAnswer)
	mux.HandleFunc("GET /answers", s.listAnswers)
	mux.HandleFunc("GET /answers/{id}", s.getAnswer)
	mux.HandleFunc("POST /answers/{id}/verify", s.verifyAnswer)
	mux.HandleFunc("GET /failures", s.listFailures)
	mux.HandleFunc("GET /conflicts", s.listConflicts)
	if mc != nil {
		mux.HandleFunc("POST /clock", s.setClock)
	}
	log.Printf("listening on %s (data=%s, mock-clock=%v)", *addr, *dataDir, *mockClock)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

type factReq struct {
	Key       string     `json:"key"`
	Value     string     `json:"value"`
	ValidFrom time.Time  `json:"valid_from"`
	ValidTo   *time.Time `json:"valid_to,omitempty"`
}

func (s *server) addFact(w http.ResponseWriter, r *http.Request) {
	var req factReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	f, conflicts, err := s.svc.AddFact(req.Key, req.Value, req.ValidFrom, req.ValidTo)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"fact": f, "conflicts": conflicts})
}

func (s *server) listFacts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Facts())
}

func (s *server) batchGet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, s.svc.BatchGet(req.Keys))
}

func (s *server) newAnswer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Question string   `json:"question"`
		Keys     []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a, err := s.svc.NewAnswer(req.Question, req.Keys)
	if errors.Is(err, memory.ErrNoValidFact) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *server) listAnswers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Answers())
}

func (s *server) getAnswer(w http.ResponseWriter, r *http.Request) {
	a, ok := s.svc.Answer(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, memory.ErrAnswerNotFound)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *server) verifyAnswer(w http.ResponseWriter, r *http.Request) {
	failures, err := s.svc.VerifyAnswer(r.PathValue("id"))
	if errors.Is(err, memory.ErrAnswerNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"failures": failures})
}

func (s *server) listFailures(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Failures())
}

func (s *server) listConflicts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.Conflicts())
}

func (s *server) setClock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Now     string `json:"now"`
		Advance string `json:"advance"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch {
	case req.Now != "":
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(req.Now))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.clock.Set(t)
	case req.Advance != "":
		d, err := time.ParseDuration(strings.TrimSpace(req.Advance))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.clock.Advance(d)
	}
	writeJSON(w, http.StatusOK, map[string]string{"now": s.clock.Now().Format(time.RFC3339)})
}
