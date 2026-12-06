package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type App struct {
	store   *Store
	mux     *http.ServeMux
	started time.Time
}

func NewApp(root string) (*App, error) {
	store, err := NewStore(root)
	if err != nil {
		return nil, err
	}
	if err := seedIfEmpty(store); err != nil {
		return nil, err
	}
	app := &App{store: store, mux: http.NewServeMux(), started: time.Now()}
	app.routes()
	return app, nil
}

func (a *App) Handler() http.Handler {
	return a.securityHeaders(a.logging(a.recoverer(a.mux)))
}

func (a *App) routes() {
	a.mux.HandleFunc("GET /api/health", a.handleHealth)
	a.mux.HandleFunc("GET /api/overview", a.handleOverview)
	a.mux.HandleFunc("GET /api/recordings", a.handleRecordings)
	a.mux.HandleFunc("GET /api/recordings/{id}", a.handleRecordingDetail)
	a.mux.HandleFunc("POST /api/recordings/{id}/analyze", a.handleAnalyze)
	a.mux.HandleFunc("GET /api/drafts/{id}", a.handleDraft)
	a.mux.HandleFunc("PATCH /api/drafts/{id}/steps/{stepID}", a.handleUpdateStep)
	a.mux.HandleFunc("DELETE /api/drafts/{id}/steps/{stepID}", a.handleDeleteStep)
	a.mux.HandleFunc("POST /api/drafts/{id}/steps/{stepID}/screenshot", a.handleReplaceScreenshot)
	a.mux.HandleFunc("POST /api/drafts/{id}/steps/{stepID}/review", a.handleReviewStep)
	a.mux.HandleFunc("POST /api/drafts/{id}/review-all", a.handleReviewAll)
	a.mux.HandleFunc("POST /api/drafts/{id}/validate", a.handleValidate)
	a.mux.HandleFunc("POST /api/drafts/{id}/archive", a.handleArchive)
	a.mux.HandleFunc("GET /api/archives", a.handleArchives)
	a.mux.HandleFunc("GET /api/archives/{id}/download", a.handleArchiveDownload)
	a.mux.HandleFunc("GET /api/archives/{id}", a.handleArchiveDetail)
	a.mux.HandleFunc("GET /api/failures", a.handleFailures)
	a.mux.HandleFunc("GET /media/{assetID}", a.handleMedia)
	a.mux.Handle("GET /", http.FileServer(http.FS(webFiles())))
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "stepsnap",
		"uptime":  time.Since(a.started).Round(time.Second).String(),
		"local":   true,
	})
}

type recordingCard struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	Source          string `json:"source"`
	CapturedAt      string `json:"capturedAt"`
	DurationMS      int64  `json:"durationMs"`
	WindowTitle     string `json:"windowTitle"`
	FrameCount      int    `json:"frameCount"`
	ClickCount      int    `json:"clickCount"`
	DraftID         string `json:"draftId,omitempty"`
	DraftVersion    int    `json:"draftVersion,omitempty"`
	DraftStatus     string `json:"draftStatus,omitempty"`
	StepCount       int    `json:"stepCount"`
	PendingReviews  int    `json:"pendingReviews"`
	ArchivedVersion int    `json:"archivedVersion"`
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	response := struct {
		Recordings []recordingCard  `json:"recordings"`
		Drafts     []*Draft         `json:"drafts"`
		Archives   []ArchiveSummary `json:"archives"`
		Failures   []Failure        `json:"failures"`
		Stats      map[string]int   `json:"stats"`
	}{}
	err := a.store.View(func(state *State) error {
		for _, rec := range state.Recordings {
			card := recordingCard{
				ID:          rec.ID,
				Name:        rec.Name,
				Description: rec.Description,
				Source:      rec.Source,
				CapturedAt:  rec.CapturedAt,
				DurationMS:  rec.DurationMS,
				WindowTitle: rec.WindowTitle,
				FrameCount:  len(rec.Frames),
			}
			for _, event := range rec.Pointer {
				if event.Kind == "click" {
					card.ClickCount++
				}
			}
			for _, draft := range state.Drafts {
				if draft.RecordingID != rec.ID {
					continue
				}
				card.DraftID = draft.ID
				card.DraftVersion = draft.Version
				card.DraftStatus = draft.Status
				card.StepCount = len(draft.Steps)
				for _, step := range draft.Steps {
					if !step.Reviewed {
						card.PendingReviews++
					}
				}
				if draft.Status == "archived" {
					card.PendingReviews = 0
				}
			}
			for _, archive := range state.Archives {
				if archive.RecordingID == rec.ID && archive.Version > card.ArchivedVersion {
					card.ArchivedVersion = archive.Version
				}
			}
			response.Recordings = append(response.Recordings, card)
		}
		response.Drafts = append(response.Drafts, state.Drafts...)
		response.Archives = append(response.Archives, state.Archives...)
		response.Failures = append(response.Failures, state.Failures...)
		return nil
	})
	if err != nil {
		serverError(w, err)
		return
	}
	sort.SliceStable(response.Archives, func(i, j int) bool {
		return response.Archives[i].ArchivedAt > response.Archives[j].ArchivedAt
	})
	sort.SliceStable(response.Failures, func(i, j int) bool {
		return response.Failures[i].CreatedAt > response.Failures[j].CreatedAt
	})
	pending := 0
	for i := range response.Drafts {
		for _, step := range response.Drafts[i].Steps {
			if !step.Reviewed && response.Drafts[i].Status != "archived" {
				pending++
			}
		}
	}
	response.Stats = map[string]int{
		"recordings":   len(response.Recordings),
		"pendingSteps": pending,
		"archives":     len(response.Archives),
		"failures":     len(response.Failures),
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *App) handleRecordings(w http.ResponseWriter, r *http.Request) {
	response := make([]recordingCard, 0)
	err := a.store.View(func(state *State) error {
		for _, rec := range state.Recordings {
			response = append(response, recordingCard{
				ID: rec.ID, Name: rec.Name, Description: rec.Description, Source: rec.Source,
				CapturedAt: rec.CapturedAt, DurationMS: rec.DurationMS, WindowTitle: rec.WindowTitle,
				FrameCount: len(rec.Frames),
			})
		}
		return nil
	})
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *App) handleRecordingDetail(w http.ResponseWriter, r *http.Request) {
	recordingID := r.PathValue("id")
	var recording *Recording
	var draft *Draft
	var archives []ArchiveSummary
	err := a.store.View(func(state *State) error {
		for _, candidate := range state.Recordings {
			if candidate.ID == recordingID {
				recording = candidate
				break
			}
		}
		if recording == nil {
			return ErrNotFound
		}
		for _, candidate := range state.Drafts {
			if candidate.RecordingID == recordingID {
				draft = candidate
			}
		}
		for _, archive := range state.Archives {
			if archive.RecordingID == recordingID {
				archives = append(archives, archive)
			}
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recording": recording, "draft": draft, "archives": archives})
}

func (a *App) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	recordingID := r.PathValue("id")
	var recording *Recording
	version := 1
	err := a.store.View(func(state *State) error {
		for _, rec := range state.Recordings {
			if rec.ID == recordingID {
				recording = rec
				break
			}
		}
		if recording == nil {
			return ErrNotFound
		}
		version = 1
		for _, archive := range state.Archives {
			if archive.RecordingID == recordingID && archive.Version >= version {
				version = archive.Version + 1
			}
		}
		for _, draft := range state.Drafts {
			if draft.RecordingID == recordingID && draft.Version >= version {
				version = draft.Version + 1
			}
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	draft, err := AnalyzeRecording(a.store, recording, version)
	if err != nil {
		logFailure(a.store, recordingID, "", "analyze", "no_actionable_change", err.Error(), nil)
		writeError(w, http.StatusUnprocessableEntity, "analyze_failed", err.Error())
		return
	}
	err = a.store.Update(func(state *State) error {
		kept := state.Drafts[:0]
		for _, existing := range state.Drafts {
			if existing.RecordingID == recordingID && existing.Status != "archived" {
				continue
			}
			kept = append(kept, existing)
		}
		state.Drafts = append(kept, draft)
		return nil
	})
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft, "recording": recording})
}

func (a *App) handleDraft(w http.ResponseWriter, r *http.Request) {
	response, status, err := a.draftView(r.PathValue("id"))
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, status, response)
}

func (a *App) draftView(draftID string) (map[string]any, int, error) {
	var draft *Draft
	var recording *Recording
	err := a.store.View(func(state *State) error {
		for _, candidate := range state.Drafts {
			if candidate.ID == draftID {
				draft = candidate
			}
		}
		if draft == nil {
			return ErrNotFound
		}
		for _, candidate := range state.Recordings {
			if candidate.ID == draft.RecordingID {
				recording = candidate
				break
			}
		}
		if recording == nil {
			return ErrNotFound
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return nil, http.StatusNotFound, nil
	}
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	return map[string]any{"draft": draft, "recording": recording}, http.StatusOK, nil
}

func (a *App) handleArchives(w http.ResponseWriter, r *http.Request) {
	var archives []ArchiveSummary
	if err := a.store.View(func(state *State) error {
		archives = append([]ArchiveSummary(nil), state.Archives...)
		return nil
	}); err != nil {
		serverError(w, err)
		return
	}
	sort.SliceStable(archives, func(i, j int) bool { return archives[i].ArchivedAt > archives[j].ArchivedAt })
	writeJSON(w, http.StatusOK, archives)
}

func (a *App) handleArchiveDetail(w http.ResponseWriter, r *http.Request) {
	summary, err := a.archiveSummary(r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	raw, err := os.ReadFile(a.store.ArchivePath(summary))
	if err != nil {
		serverError(w, err)
		return
	}
	var archive Archive
	if err := json.Unmarshal(raw, &archive); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": summary, "archive": archive})
}

func (a *App) handleArchiveDownload(w http.ResponseWriter, r *http.Request) {
	summary, err := a.archiveSummary(r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	path := a.store.ArchivePath(summary)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(path)))
	http.ServeFile(w, r, path)
}

func (a *App) archiveSummary(id string) (ArchiveSummary, error) {
	var summary ArchiveSummary
	found := false
	err := a.store.View(func(state *State) error {
		for _, candidate := range state.Archives {
			if candidate.ID == id {
				summary, found = candidate, true
				break
			}
		}
		return nil
	})
	if err != nil {
		return ArchiveSummary{}, err
	}
	if !found {
		return ArchiveSummary{}, ErrNotFound
	}
	return summary, nil
}

func (a *App) handleFailures(w http.ResponseWriter, r *http.Request) {
	var failures []Failure
	if err := a.store.View(func(state *State) error {
		failures = append([]Failure(nil), state.Failures...)
		return nil
	}); err != nil {
		serverError(w, err)
		return
	}
	sort.SliceStable(failures, func(i, j int) bool { return failures[i].CreatedAt > failures[j].CreatedAt })
	writeJSON(w, http.StatusOK, failures)
}

func (a *App) handleMedia(w http.ResponseWriter, r *http.Request) {
	path, asset, err := a.store.AssetPath(r.PathValue("assetID"))
	if errors.Is(err, ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", asset.MIME)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, path)
}

func (a *App) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (a *App) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func (a *App) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic: %v", recovered)
				writeError(w, http.StatusInternalServerError, "internal_error", "服务内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("server error: %v", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "读取本地数据失败")
}

func notFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "记录不存在")
}
