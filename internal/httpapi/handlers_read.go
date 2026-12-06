package httpapi

import (
	"net/http"

	"memoryreview/internal/domain"
)

func (s *Server) handleReviews(w http.ResponseWriter, r *http.Request) {
	queue := domain.NormalizeQueue(r.URL.Query().Get("queue"))
	status := r.URL.Query().Get("status")
	items := s.service.Reviews(queue, status)
	writeJSON(w, http.StatusOK, "ok", "", map[string]any{
		"queue":   queue,
		"status":  status,
		"count":   len(items),
		"reviews": items,
	})
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	item, err := s.service.Review(r.PathValue("id"))
	if err != nil {
		writeError(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, "ok", "", item)
}

func (s *Server) handleReviewRecords(w http.ResponseWriter, _ *http.Request) {
	records := s.service.ReviewRecords()
	writeJSON(w, http.StatusOK, "ok", "", map[string]any{
		"count":   len(records),
		"reviews": records,
	})
}

func (s *Server) handleMemories(w http.ResponseWriter, _ *http.Request) {
	memories := s.service.Memories()
	writeJSON(w, http.StatusOK, "ok", "", map[string]any{
		"count":    len(memories),
		"memories": memories,
	})
}

func (s *Server) handleMemory(w http.ResponseWriter, r *http.Request) {
	memory, err := s.service.Memory(r.PathValue("user"), r.PathValue("key"))
	if err != nil {
		writeError(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, "ok", "", memory)
}

func (s *Server) handleQuarantines(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	items := s.service.Quarantines(status)
	writeJSON(w, http.StatusOK, "ok", "", map[string]any{
		"status":      status,
		"count":       len(items),
		"quarantines": items,
	})
}

func (s *Server) handleQuarantine(w http.ResponseWriter, r *http.Request) {
	item, err := s.service.Quarantine(r.PathValue("id"))
	if err != nil {
		writeError(w, err, nil)
		return
	}
	writeJSON(w, http.StatusOK, "ok", "", item)
}

func (s *Server) handleArchive(w http.ResponseWriter, _ *http.Request) {
	records := s.service.ArchiveRecords()
	writeJSON(w, http.StatusOK, "ok", "", map[string]any{
		"count":   len(records),
		"records": records,
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, _ *http.Request) {
	events := s.service.Events()
	writeJSON(w, http.StatusOK, "ok", "", map[string]any{
		"count":  len(events),
		"events": events,
	})
}

func (s *Server) handleMockPreferences(w http.ResponseWriter, _ *http.Request) {
	entries := s.service.MockPreferences()
	writeJSON(w, http.StatusOK, "ok", "local fuzzy preference fixture", map[string]any{
		"count":       len(entries),
		"preferences": entries,
	})
}
