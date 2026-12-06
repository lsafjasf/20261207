package main

import (
	"fmt"
	"sort"
	"strings"
)

type SourceBoardFilter struct {
	UserID          string
	ProjectID       string
	Purpose         string
	IncludeInactive bool
}

type BoardGroup struct {
	Key         string           `json:"key"`
	Purpose     string           `json:"purpose"`
	Values      []string         `json:"values"`
	Conflicting bool             `json:"conflicting"`
	Entries     []map[string]any `json:"entries"`
	Sources     []map[string]any `json:"sources"`
}

type SourceBoard struct {
	Service       string       `json:"service"`
	APIVersion    string       `json:"apiVersion"`
	UserID        string       `json:"userId"`
	ProjectID     string       `json:"projectId,omitempty"`
	Purpose       string       `json:"purpose"`
	GeneratedAt   interface{}  `json:"generatedAt"`
	Isolation     string       `json:"isolation"`
	CrossProject  bool         `json:"crossProjectView"`
	ConflictCount int          `json:"conflictCount"`
	Groups        []BoardGroup `json:"groups"`
}

func withInterfaceVersion(view map[string]any, version string) map[string]any {
	view["interfaceVersion"] = version
	return view
}

func sourceDedupeKey(source map[string]any) string {
	return fmt.Sprintf("%v|%v|%v", source["kind"], source["label"], source["reference"])
}

func (s *Service) BuildSourceBoard(actor Actor, apiVersion string, filter SourceBoardFilter) (SourceBoard, error) {
	purpose, err := normalizePurpose(filter.Purpose)
	if err != nil {
		return SourceBoard{}, err
	}
	owner := strings.TrimSpace(filter.UserID)
	if owner == "" {
		owner = actor.UserID
	}
	projectID := strings.TrimSpace(filter.ProjectID)

	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	now := s.Now()
	projectNames := map[string]string{}
	for _, project := range state.Projects {
		projectNames[project.ID] = project.Name
	}

	groupMap := map[string]*BoardGroup{}
	ensureGroup := func(key string) *BoardGroup {
		group, ok := groupMap[key]
		if !ok {
			group = &BoardGroup{Key: key, Purpose: purpose, Values: []string{}, Entries: []map[string]any{}, Sources: []map[string]any{}}
			groupMap[key] = group
		}
		return group
	}
	addEntry := func(entityType string, projectIDValue, key, value string, view map[string]any) {
		view["entityType"] = entityType
		view["projectName"] = projectNames[projectIDValue]
		withInterfaceVersion(view, apiVersion)
		group := ensureGroup(key)
		group.Entries = append(group.Entries, view)
		source, _ := view["source"].(map[string]any)
		if source != nil {
			known := false
			key := sourceDedupeKey(source)
			for _, existing := range group.Sources {
				if sourceDedupeKey(existing) == key {
					known = true
					break
				}
			}
			if !known {
				group.Sources = append(group.Sources, source)
			}
		}
	}

	for _, candidate := range state.Candidates {
		if candidate.UserID != owner || candidate.Purpose != purpose {
			continue
		}
		if projectID != "" && candidate.ProjectID != projectID {
			continue
		}
		if !filter.IncludeInactive && candidate.Status != StatusCandidatePending && candidate.Status != StatusCandidateMerged {
			continue
		}
		if !filter.IncludeInactive && !candidate.Validity.ActiveAt(now) && candidate.Status != StatusCandidateInvalid {
			continue
		}
		addEntry("candidate", candidate.ProjectID, candidate.Key, candidate.Value, CandidateView(candidate, actor, now))
	}
	for _, memory := range state.Memories {
		if memory.UserID != owner || memory.Purpose != purpose {
			continue
		}
		if projectID != "" && memory.ProjectID != projectID {
			continue
		}
		if !filter.IncludeInactive && memory.Status != StatusMemoryActive {
			continue
		}
		if !filter.IncludeInactive && !memory.Validity.ActiveAt(now) {
			continue
		}
		addEntry("memory", memory.ProjectID, memory.Key, memory.Value, MemoryView(memory, actor, now))
	}

	groups := make([]BoardGroup, 0, len(groupMap))
	conflictCount := 0
	for _, group := range groupMap {
		valueSet := map[string]bool{}
		for _, entry := range group.Entries {
			effective, _ := entry["effectiveStatus"].(string)
			status, _ := entry["status"].(string)
			if effective == StatusExpired || effective == StatusCandidateInvalid || status == StatusCandidateRejected || status == StatusMemoryInvalid || status == StatusMemorySuperseded {
				continue
			}
			if value, ok := entry["value"].(string); ok && value != "" {
				valueSet[value] = true
			}
		}
		group.Values = make([]string, 0, len(valueSet))
		for value := range valueSet {
			group.Values = append(group.Values, value)
		}
		sort.Strings(group.Values)
		group.Conflicting = len(group.Values) > 1
		if group.Conflicting {
			conflictCount++
		}
		sort.Slice(group.Entries, func(i, j int) bool {
			pi, _ := group.Entries[i]["projectId"].(string)
			pj, _ := group.Entries[j]["projectId"].(string)
			if pi != pj {
				return pi < pj
			}
			ei, _ := group.Entries[i]["entityType"].(string)
			ej, _ := group.Entries[j]["entityType"].(string)
			return ei < ej
		})
		sort.Slice(group.Sources, func(i, j int) bool {
			li, _ := group.Sources[i]["label"].(string)
			lj, _ := group.Sources[j]["label"].(string)
			return li < lj
		})
		groups = append(groups, *group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Key < groups[j].Key })

	return SourceBoard{
		Service: ServiceName, APIVersion: apiVersion, UserID: owner, ProjectID: projectID,
		Purpose: purpose, GeneratedAt: now, Isolation: "user|project|purpose|validity",
		CrossProject: projectID == "", ConflictCount: conflictCount, Groups: groups,
	}, nil
}
