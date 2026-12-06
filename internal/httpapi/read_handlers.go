package httpapi

import (
	"net/http"
	"strconv"

	"handoff-gateway/internal/mock"
	"handoff-gateway/internal/service"
)

func (s *Server) handleAgents(w http.ResponseWriter, _ *http.Request) {
	agents, err := s.svc.Agents()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"agents": agents, "count": len(agents)})
}

func (s *Server) handleMemories(w http.ResponseWriter, _ *http.Request) {
	memories, err := s.svc.Memories()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"memories": memories, "count": len(memories)})
}

func (s *Server) handleGrants(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := service.GrantFilter{
		HandoffID: q.Get("handoffId"),
		AgentID:   q.Get("agentId"),
		MemoryID:  q.Get("memoryId"),
		TaskID:    q.Get("taskId"),
		Status:    q.Get("status"),
	}
	if raw := q.Get("runNumber"); raw != "" {
		number, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeServiceError(w, serviceValidationError("runNumber must be an integer: %v", err))
			return
		}
		filter.RunNumber = number
	}
	grants, err := s.svc.Grants(filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"authorizations": grants, "count": len(grants)})
}

func (s *Server) handleLeases(w http.ResponseWriter, _ *http.Request) {
	leases, err := s.svc.Leases()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"leases": leases, "count": len(leases)})
}

func (s *Server) handleRuns(w http.ResponseWriter, _ *http.Request) {
	runs, err := s.svc.Runs()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"runs": runs, "count": len(runs)})
}

func (s *Server) handleSnapshots(w http.ResponseWriter, _ *http.Request) {
	snapshots, err := s.svc.Snapshots()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"snapshots": snapshots, "count": len(snapshots)})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	events, err := s.svc.Events()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	limit := len(events)
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n < limit {
			events = events[len(events)-n:]
			limit = n
		}
	}
	writeData(w, http.StatusOK, map[string]any{"events": events, "count": len(events), "returned": limit})
}

func (s *Server) handleReconcile(w http.ResponseWriter, _ *http.Request) {
	report, err := s.svc.Reconcile()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, report)
}

func (s *Server) handleMockScenario(w http.ResponseWriter, _ *http.Request) {
	report, err := mock.RunIsolated(mock.ScenarioDir(s.svc.DataDir()), true)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeData(w, http.StatusOK, report)
}
