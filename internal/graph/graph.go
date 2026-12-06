// Package graph implements the typed reference graph used to locate every
// object affected by a preference correction. Edges are stored as
// dependent -> dependency (for example cache -> summary -> preference), so
// impact analysis walks reverse edges from the preference root.
package graph

import (
	"sort"
)

// Node is a graph vertex. Builder names the mock recomputation function.
type Node struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Builder string `json:"builder,omitempty"`
}

// Edge links a dependent object to the reference it derives from.
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

// Graph is a directed reference graph with deterministic traversal order.
type Graph struct {
	Nodes map[string]Node `json:"nodes"`
	Edges []Edge          `json:"edges"`
}

// New returns an empty graph.
func New() *Graph {
	return &Graph{Nodes: map[string]Node{}}
}

// AddNode registers a node.
func (g *Graph) AddNode(n Node) {
	if g.Nodes == nil {
		g.Nodes = map[string]Node{}
	}
	g.Nodes[n.ID] = n
}

// AddEdge appends an edge and validates both endpoints.
func (g *Graph) AddEdge(from, to, edgeType string) error {
	if _, ok := g.Nodes[from]; !ok {
		return &MissingNodeError{ID: from}
	}
	if _, ok := g.Nodes[to]; !ok {
		return &MissingNodeError{ID: to}
	}
	g.Edges = append(g.Edges, Edge{From: from, To: to, Type: edgeType})
	return nil
}

// MissingNodeError indicates an edge endpoint that was never registered.
type MissingNodeError struct{ ID string }

func (e *MissingNodeError) Error() string { return "graph node not registered: " + e.ID }

// ImpactHit is one reached object with a shortest reference path from root.
type ImpactHit struct {
	Node  Node
	Depth int
	Path  []string // root -> ... -> hit, following reverse reference edges
	Via   string   // edge type used to enter the hit
}

// ReverseBFS locates every object transitively referencing root. Walk order
// is deterministic because neighbour IDs are sorted. The returned slice is
// in BFS discovery order (shallowest first).
func (g *Graph) ReverseBFS(root string) []ImpactHit {
	if _, ok := g.Nodes[root]; !ok {
		return nil
	}
	rev := make(map[string][]Edge)
	for _, e := range g.Edges {
		rev[e.To] = append(rev[e.To], e)
	}
	for id := range rev {
		sort.Slice(rev[id], func(i, j int) bool { return rev[id][i].From < rev[id][j].From })
	}

	hits := []ImpactHit{{Node: g.Nodes[root], Depth: 0, Path: []string{root}, Via: ""}}
	visited := map[string]bool{root: true}
	queue := []string{root}
	pathOf := map[string][]string{root: {root}}
	depthOf := map[string]int{root: 0}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range rev[cur] {
			next := e.From
			if visited[next] {
				continue
			}
			visited[next] = true
			depthOf[next] = depthOf[cur] + 1
			path := append(append([]string{}, pathOf[cur]...), next)
			pathOf[next] = path
			queue = append(queue, next)
			hits = append(hits, ImpactHit{
				Node:  g.Nodes[next],
				Depth: depthOf[next],
				Path:  path,
				Via:   e.Type,
			})
		}
	}
	return hits
}

// Dependents returns the direct objects that reference id (reverse edges).
// IDs are sorted for stable output.
func (g *Graph) Dependents(id string) []string {
	var out []string
	for _, e := range g.Edges {
		if e.To == id {
			out = append(out, e.From)
		}
	}
	sort.Strings(out)
	return out
}

// OutgoingEdges returns edges whose From is id.
func (g *Graph) OutgoingEdges(id string) []Edge {
	var out []Edge
	for _, e := range g.Edges {
		if e.From == id {
			out = append(out, e)
		}
	}
	return out
}
