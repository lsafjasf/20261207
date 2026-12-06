package mocksource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// PreviousRevision is the baseline revision used for local diffs.
const PreviousRevision = "2026.09.0"

// previousBodies holds the pre-update templates. Templates missing here are
// new in the current revision.
var previousBodies = map[string]string{
	"go.mod": `module {{.Module}}

go 1.23
`,
	"main.go": `// {{.ServiceName}} HTTP service skeleton.
package main

import "net/http"

func main() {
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	_ = http.ListenAndServe(":8080", nil)
}
`,
	"config.yaml": `service: {{.ServiceName}}
go_version: "1.23"
`,
}

// Server is the in-process mock template source.
type Server struct {
	mu     sync.Mutex
	runNo  int64
	state  string
	server *http.Server
}

// NewServer creates a mock server. When stateFile is non-empty the run
// counter is persisted there so restarted servers keep increasing run_no.
func NewServer(stateFile string) *Server {
	s := &Server{state: stateFile}
	s.runNo = loadRunNo(stateFile)
	return s
}

// Handler exposes the mock routes for use in tests.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", s.handleStatus)
	mux.HandleFunc("GET /templates/{name}", s.handleTemplate)
	mux.HandleFunc("GET /diff", s.handleDiff)
	return mux
}

// Serve starts an HTTP server on a loopback listener and blocks until ctx is
// cancelled. Non-loopback addresses are rejected to preserve the boundary.
func (s *Server) Serve(ctx context.Context, addr string) error {
	host := addr
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		host = addr[:i]
	}
	host = strings.Trim(host, "[]")
	if host != "" && host != "localhost" && !net.ParseIP(host).IsLoopback() {
		return fmt.Errorf("mock server may only bind loopback addresses, got %q", addr)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("mock listen: %w", err)
	}
	s.server = &http.Server{Handler: s.Handler()}
	errCh := make(chan error, 1)
	go func() { errCh <- s.server.Serve(ln) }()
	fmt.Printf("mock template source listening on http://%s (revision %s)\n",
		ln.Addr().String(), Revision)
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2e9)
	defer cancel()
	_ = s.server.Shutdown(shutdownCtx)
	err = <-errCh
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) nextRunNo() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runNo++
	storeRunNo(s.state, s.runNo)
	return s.runNo
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	runNo := s.nextRunNo()
	writeJSON(w, Status{
		Status:         "ok",
		Revision:       Revision,
		RunNo:          runNo,
		TemplatesCount: len(Templates),
	})
}

func (s *Server) handleTemplate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	body, ok := Templates[name]
	if !ok {
		http.Error(w, "unknown template: "+name, http.StatusNotFound)
		return
	}
	from := PreviousRevision
	if _, existed := previousBodies[name]; !existed {
		from = ""
	}
	writeJSON(w, map[string]any{
		"name":     name,
		"body":     body,
		"run_no":   s.nextRunNo(),
		"rev_from": from,
		"rev_to":   Revision,
	})
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	from := r.URL.Query().Get("from")
	body, ok := Templates[name]
	if !ok {
		http.Error(w, "unknown template: "+name, http.StatusNotFound)
		return
	}
	old, existed := previousBodies[name]
	if from != "" && from != PreviousRevision {
		http.Error(w, "unknown revision: "+from, http.StatusBadRequest)
		return
	}
	diff := lineDiff(name, old, body, !existed)
	diff.RunNo = s.nextRunNo()
	writeJSON(w, diff)
}

// lineDiff computes a minimal +/- diff between two template bodies.
func lineDiff(name, oldBody, newBody string, isNew bool) Diff {
	oldLines := splitLines(oldBody)
	newLines := splitLines(newBody)
	oldSet := map[string]int{}
	for _, line := range oldLines {
		oldSet[line]++
	}
	newSet := map[string]int{}
	for _, line := range newLines {
		newSet[line]++
	}
	var lines []string
	changed := false
	for _, line := range oldLines {
		if newSet[line] > 0 {
			newSet[line]--
			continue
		}
		lines = append(lines, "- "+line)
		changed = true
	}
	for _, line := range newLines {
		if oldSet[line] > 0 {
			oldSet[line]--
			continue
		}
		lines = append(lines, "+ "+line)
		changed = true
	}
	from := PreviousRevision
	if isNew {
		from = ""
	}
	return Diff{Name: name, RevFrom: from, RevTo: Revision, Changed: changed, Lines: lines}
}

func splitLines(body string) []string {
	body = strings.TrimSuffix(body, "\n")
	if body == "" {
		return nil
	}
	return strings.Split(body, "\n")
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func loadRunNo(stateFile string) int64 {
	if stateFile == "" {
		return 0
	}
	raw, err := readState(stateFile)
	if err != nil {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
