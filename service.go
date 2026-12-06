package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var safeIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,95}$`)

type Service struct {
	store *Store
	clock func() time.Time
	mu    sync.Mutex
}

func NewService(store *Store) *Service {
	return &Service{store: store, clock: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) Store() *Store { return s.store }

func (s *Service) Now() time.Time { return s.clock().UTC() }

func (s *Service) SetClock(now time.Time) {
	s.clock = func() time.Time { return now.UTC() }
}

func SystemActor() Actor {
	return Actor{UserID: "system", Role: RoleAdmin, Permissions: permissionsForRole(RoleAdmin)}
}

func (s *Service) SeedMock(actor Actor) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seed := SeedMockData(s.Now())
	state := s.store.Data()
	added := 0
	for _, project := range seed.Projects {
		if !hasProject(state, project.ID) {
			state.Projects = append(state.Projects, project)
			added++
		}
	}
	for _, candidate := range seed.Candidates {
		if !hasCandidate(state, candidate.ID) {
			state.Candidates = append(state.Candidates, candidate)
			added++
		}
	}
	for _, memory := range seed.Memories {
		if !hasMemory(state, memory.ID) {
			state.Memories = append(state.Memories, memory)
			added++
		}
	}
	if added > 0 {
		s.recordAuditLocked(actor, "mock.seed", "state", "mock-20261207", StatusCandidateMerged, map[string]any{"added": added, "scenario": "opposite-indent"})
		if err := s.store.Persist(); err != nil {
			return 0, err
		}
	}
	return added, nil
}

func hasProject(state *State, id string) bool {
	for i := range state.Projects {
		if state.Projects[i].ID == id {
			return true
		}
	}
	return false
}

func hasCandidate(state *State, id string) bool {
	for i := range state.Candidates {
		if state.Candidates[i].ID == id {
			return true
		}
	}
	return false
}

func hasMemory(state *State, id string) bool {
	for i := range state.Memories {
		if state.Memories[i].ID == id {
			return true
		}
	}
	return false
}

func findProjectIndex(state *State, id string) int {
	for i := range state.Projects {
		if state.Projects[i].ID == id {
			return i
		}
	}
	return -1
}

func findCandidateIndex(state *State, id string) int {
	for i := range state.Candidates {
		if state.Candidates[i].ID == id {
			return i
		}
	}
	return -1
}

func findMemoryIndex(state *State, id string) int {
	for i := range state.Memories {
		if state.Memories[i].ID == id {
			return i
		}
	}
	return -1
}

func findAuthorizationIndex(state *State, id string) int {
	for i := range state.Authorizations {
		if state.Authorizations[i].ID == id {
			return i
		}
	}
	return -1
}

func findSessionIndex(state *State, id string) int {
	for i := range state.Sessions {
		if state.Sessions[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Service) recordFailureLocked(actor Actor, operation, code, message string, status int, refs map[string]any) FailureRecord {
	record := FailureRecord{
		ID:         s.store.NextID("fail"),
		At:         s.Now(),
		ActorID:    actor.UserID,
		Role:       actor.Role,
		Operation:  operation,
		Code:       code,
		Message:    message,
		HTTPStatus: status,
		Details:    map[string]any{},
	}
	for key, value := range refs {
		switch key {
		case "projectId":
			record.ProjectID = fmt.Sprint(value)
		case "resourceType":
			record.ResourceType = fmt.Sprint(value)
		case "resourceId":
			record.ResourceID = fmt.Sprint(value)
		default:
			record.Details[key] = value
		}
	}
	state := s.store.Data()
	state.Failures = append(state.Failures, record)
	return record
}

func (s *Service) recordAuditLocked(actor Actor, action, resourceType, resourceID, result string, details map[string]any) AuditEvent {
	event := AuditEvent{
		ID:           s.store.NextID("audit"),
		At:           s.Now(),
		ActorID:      actor.UserID,
		Role:         actor.Role,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Result:       result,
		Details:      details,
	}
	s.store.Data().Audit = append(s.store.Data().Audit, event)
	return event
}

func validateID(id, field string) error {
	if !safeIDPattern.MatchString(id) {
		return NewAPIError(400, "invalid_id", field+" must contain only letters, digits, dots, underscores, colons or hyphens")
	}
	return nil
}

func normalizePurpose(purpose string) (string, error) {
	purpose = strings.TrimSpace(purpose)
	if purpose == "" {
		return "", NewAPIError(400, "purpose_required", "purpose is required to isolate memory candidates")
	}
	if len(purpose) > 80 {
		return "", NewAPIError(400, "invalid_purpose", "purpose must be at most 80 characters")
	}
	return purpose, nil
}

type CreateProjectRequest struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	UserID string `json:"userId"`
}

func (s *Service) CreateProject(actor Actor, req CreateProjectRequest) (Project, error) {
	if err := RequirePermission(actor, PermissionProjectCreate); err != nil {
		return Project{}, err
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return Project{}, NewAPIError(400, "name_required", "project name is required")
	}
	owner := strings.TrimSpace(req.UserID)
	if owner == "" {
		owner = actor.UserID
	}
	id := strings.TrimSpace(req.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	if id != "" {
		if err := validateID(id, "project id"); err != nil {
			return Project{}, err
		}
		if findProjectIndex(state, id) >= 0 {
			return Project{}, NewAPIError(409, "project_exists", "project id already exists", map[string]any{"projectId": id})
		}
	} else {
		id = s.store.NextID("proj")
	}
	project := Project{ID: id, UserID: owner, Name: req.Name, Status: StatusProjectActive, CreatedAt: s.Now()}
	state.Projects = append(state.Projects, project)
	s.recordAuditLocked(actor, "project.create", "project", id, StatusProjectActive, map[string]any{"name": req.Name})
	if err := s.store.Persist(); err != nil {
		return Project{}, err
	}
	return project, nil
}

func (s *Service) ListProjects(actor Actor) []Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	projects := append([]Project(nil), s.store.Data().Projects...)
	sort.Slice(projects, func(i, j int) bool { return projects[i].CreatedAt.After(projects[j].CreatedAt) })
	return projects
}

func (s *Service) GetProject(id string) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := findProjectIndex(s.store.Data(), id)
	if index < 0 {
		return Project{}, NewAPIError(404, "project_not_found", "project does not exist", map[string]any{"projectId": id})
	}
	return s.store.Data().Projects[index], nil
}

type CandidateFilter struct {
	UserID         string
	ProjectID      string
	Purpose        string
	Status         string
	IncludeExpired bool
}

func (s *Service) ListCandidates(filter CandidateFilter) []Candidate {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now()
	var result []Candidate
	for _, candidate := range s.store.Data().Candidates {
		if filter.UserID != "" && candidate.UserID != filter.UserID {
			continue
		}
		if filter.ProjectID != "" && candidate.ProjectID != filter.ProjectID {
			continue
		}
		if filter.Purpose != "" && candidate.Purpose != filter.Purpose {
			continue
		}
		if filter.Status != "" && candidate.Status != filter.Status {
			continue
		}
		if !filter.IncludeExpired && !candidate.Validity.ActiveAt(now) && candidate.Status != StatusCandidateInvalid {
			continue
		}
		result = append(result, candidate)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) GetCandidate(id string) (Candidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := findCandidateIndex(s.store.Data(), id)
	if index < 0 {
		return Candidate{}, NewAPIError(404, "candidate_not_found", "memory candidate does not exist", map[string]any{"candidateId": id})
	}
	return s.store.Data().Candidates[index], nil
}

type MemoryFilter struct {
	UserID    string
	ProjectID string
	Purpose   string
	Status    string
}

func (s *Service) ListMemories(filter MemoryFilter) []Memory {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []Memory
	for _, memory := range s.store.Data().Memories {
		if filter.UserID != "" && memory.UserID != filter.UserID {
			continue
		}
		if filter.ProjectID != "" && memory.ProjectID != filter.ProjectID {
			continue
		}
		if filter.Purpose != "" && memory.Purpose != filter.Purpose {
			continue
		}
		if filter.Status != "" && memory.Status != filter.Status {
			continue
		}
		result = append(result, memory)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) GetMemory(id string) (Memory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := findMemoryIndex(s.store.Data(), id)
	if index < 0 {
		return Memory{}, NewAPIError(404, "memory_not_found", "memory does not exist", map[string]any{"memoryId": id})
	}
	return s.store.Data().Memories[index], nil
}

type CreateSessionRequest struct {
	ID        string `json:"id"`
	UserID    string `json:"userId"`
	ProjectID string `json:"projectId"`
	Purpose   string `json:"purpose"`
	Label     string `json:"label"`
}

func (s *Service) CreateSession(actor Actor, req CreateSessionRequest) (Session, error) {
	if err := RequirePermission(actor, PermissionSessionCreate); err != nil {
		return Session{}, err
	}
	purpose, err := normalizePurpose(req.Purpose)
	if err != nil {
		return Session{}, err
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	if req.ProjectID == "" {
		return Session{}, NewAPIError(400, "project_required", "projectId is required for session isolation")
	}
	owner := strings.TrimSpace(req.UserID)
	if owner == "" {
		owner = actor.UserID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	projectIndex := findProjectIndex(state, req.ProjectID)
	if projectIndex < 0 {
		s.recordFailureLocked(actor, "session.create", "project_not_found", "cannot create session for unknown project", 404, map[string]any{"projectId": req.ProjectID, "resourceType": "session"})
		_ = s.store.Persist()
		return Session{}, NewAPIError(404, "project_not_found", "project does not exist", map[string]any{"projectId": req.ProjectID})
	}
	if state.Projects[projectIndex].Status == StatusProjectDeleted {
		s.recordFailureLocked(actor, "session.create", ReasonProjectDeleted, "cannot create session after project deletion", 409, map[string]any{"projectId": req.ProjectID, "resourceType": "session"})
		_ = s.store.Persist()
		return Session{}, NewAPIError(409, ReasonProjectDeleted, "project is deleted; its preferences cannot enter a new session", map[string]any{"projectId": req.ProjectID})
	}
	id := strings.TrimSpace(req.ID)
	if id != "" {
		if err := validateID(id, "session id"); err != nil {
			return Session{}, err
		}
		if findSessionIndex(state, id) >= 0 {
			return Session{}, NewAPIError(409, "session_exists", "session id already exists", map[string]any{"sessionId": id})
		}
	} else {
		id = s.store.NextID("sess")
	}
	session := Session{ID: id, UserID: owner, ProjectID: req.ProjectID, Purpose: purpose, Label: strings.TrimSpace(req.Label), Status: StatusSessionActive, CreatedAt: s.Now(), UpdatedAt: s.Now()}
	state.Sessions = append(state.Sessions, session)
	s.recordAuditLocked(actor, "session.create", "session", id, StatusSessionActive, map[string]any{"projectId": req.ProjectID, "purpose": purpose})
	if err := s.store.Persist(); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *Service) GetSession(id string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := findSessionIndex(s.store.Data(), id)
	if index < 0 {
		return Session{}, NewAPIError(404, "session_not_found", "session does not exist", map[string]any{"sessionId": id})
	}
	return s.store.Data().Sessions[index], nil
}

func (s *Service) SessionPreferences(sessionID string) (Session, []Memory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	sessionIndex := findSessionIndex(state, sessionID)
	if sessionIndex < 0 {
		return Session{}, nil, NewAPIError(404, "session_not_found", "session does not exist", map[string]any{"sessionId": sessionID})
	}
	session := state.Sessions[sessionIndex]
	projectIndex := findProjectIndex(state, session.ProjectID)
	if projectIndex >= 0 && state.Projects[projectIndex].Status == StatusProjectDeleted {
		return session, nil, NewAPIError(409, ReasonProjectDeleted, "session project was deleted and its preferences were invalidated", map[string]any{"projectId": session.ProjectID})
	}
	now := s.Now()
	var preferences []Memory
	for _, memory := range state.Memories {
		if memory.UserID != session.UserID || memory.ProjectID != session.ProjectID || memory.Purpose != session.Purpose {
			continue
		}
		if memory.Status != StatusMemoryActive || !memory.Validity.ActiveAt(now) {
			continue
		}
		if memory.BorrowAuthorizationID != "" {
			authIndex := findAuthorizationIndex(state, memory.BorrowAuthorizationID)
			if authIndex < 0 || !authorizationActive(state.Authorizations[authIndex], now) {
				continue
			}
		}
		preferences = append(preferences, memory)
	}
	sort.Slice(preferences, func(i, j int) bool { return preferences[i].Key < preferences[j].Key })
	return session, preferences, nil
}

func authorizationActive(auth Authorization, now time.Time) bool {
	if auth.Status != StatusAuthorizationActive {
		return false
	}
	return auth.ExpiresAt == nil || !now.After(*auth.ExpiresAt)
}
