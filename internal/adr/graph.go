package adr

import "fmt"

func nodeID(decisionID string, version int) string {
	return fmt.Sprintf("%s@v%d", decisionID, version)
}

// References resolves a decision's references, always showing the referenced
// decision's current status so stale (e.g. deprecated) links are visible.
func (s *Service) References(id string) ([]ReferenceView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decisions[id]
	if !ok {
		return nil, ErrNotFound
	}
	latest := d.Latest()
	views := make([]ReferenceView, 0, len(latest.References))
	for _, ref := range latest.References {
		target, ok := s.decisions[ref]
		if !ok {
			views = append(views, ReferenceView{ID: ref, Status: StatusDeprecated,
				Historical: true, Link: "/decisions/" + ref + "/history"})
			continue
		}
		t := target.Latest()
		views = append(views, ReferenceView{
			ID: target.ID, Title: t.Title, Version: t.Version, Status: t.Status,
			Historical: t.Status == StatusDeprecated || t.Status == StatusSuperseded,
			Link:       fmt.Sprintf("/decisions/%s/versions/%d", target.ID, t.Version),
		})
	}
	return views, nil
}

// Graph builds the relationship graph maintained per decision version.
// Every version is a node; version chains and reference links are edges.
func (s *Service) Graph() Graph {
	s.mu.Lock()
	defer s.mu.Unlock()

	g := Graph{}
	ids := make([]string, 0, len(s.decisions))
	for id := range s.decisions {
		ids = append(ids, id)
	}
	sortStrings(ids)

	for _, id := range ids {
		d := s.decisions[id]
		for i, v := range d.Versions {
			g.Nodes = append(g.Nodes, GraphNode{
				ID: nodeID(id, v.Version), Version: v.Version, Title: v.Title,
				Status: v.Status, Current: v.Version == d.Current,
			})
			if i > 0 {
				g.Edges = append(g.Edges, GraphEdge{
					From: nodeID(id, d.Versions[i-1].Version),
					To:   nodeID(id, v.Version), Type: "revision",
					Status: v.Status,
				})
			}
			for _, ref := range v.References {
				status := Status("")
				to := ref
				if target, ok := s.decisions[ref]; ok {
					status = target.Latest().Status
					to = nodeID(ref, target.Current)
				} else {
					status = StatusDeprecated
				}
				g.Edges = append(g.Edges, GraphEdge{
					From: nodeID(id, v.Version), To: to,
					Type: "references", Status: status,
				})
			}
		}
	}
	return g
}

func sortStrings(x []string) {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && x[j-1] > x[j]; j-- {
			x[j-1], x[j] = x[j], x[j-1]
		}
	}
}
