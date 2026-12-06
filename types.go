package main

import "time"

// SnippetStatus marks whether a snippet version is servable.
type SnippetStatus string

const (
	StatusOnline  SnippetStatus = "online"
	StatusOffline SnippetStatus = "offline"
)

// Snippet is a citable code fragment: exact file lines, never generated prose.
type Snippet struct {
	ID       string        `json:"id"`
	SymbolID string        `json:"symbolId"`
	Symbol   string        `json:"symbol"`
	Kind     string        `json:"kind"` // func, method, class
	Lang     string        `json:"lang"`
	Repo     string        `json:"repo"`
	Path     string        `json:"path"`
	Start    int           `json:"startLine"`
	End      int           `json:"endLine"`
	Content  string        `json:"content"`
	Version  int           `json:"version"`
	Digest   string        `json:"digest"`
	Status   SnippetStatus `json:"status"`
	RunID    string        `json:"runId"`
}

// SearchHit is a ranked, citable result with provenance attached.
type SearchHit struct {
	Snippet   Snippet  `json:"snippet"`
	Score     float64  `json:"score"`
	SymbolHit bool     `json:"symbolHit"`
	Callers   []string `json:"callers,omitempty"`
}

// QuerySnapshot persists one executed query and its hits.
type QuerySnapshot struct {
	ID        string      `json:"id"`
	Query     string      `json:"query"`
	Lang      string      `json:"lang,omitempty"`
	Hits      []SearchHit `json:"hits"`
	RunID     string      `json:"runId"`
	CreatedAt time.Time   `json:"createdAt"`
}

// StaleFile records a file version whose snippets were taken offline.
type StaleFile struct {
	Path      string    `json:"path"`
	Repo      string    `json:"repo"`
	OldDigest string    `json:"oldDigest"`
	NewDigest string    `json:"newDigest"`
	Reason    string    `json:"reason"` // updated, deleted
	OfflineAt time.Time `json:"offlineAt"`
	RunID     string    `json:"runId"`
}

// Receipt is an audit record persisted for every mutation or query.
type Receipt struct {
	ID        string    `json:"id"`
	Op        string    `json:"op"` // search, update, rename, submission...
	Detail    string    `json:"detail"`
	RunID     string    `json:"runId"`
	CreatedAt time.Time `json:"createdAt"`
}

// Submission is a staged processing entry: search -> definition -> callers.
type Submission struct {
	ID         string      `json:"id"`
	Query      string      `json:"query"`
	Stage      string      `json:"stage"` // searched, defined, called, done
	Status     string      `json:"status"`
	RunID      string      `json:"runId"`
	Hits       []SearchHit `json:"hits,omitempty"`
	Definition *Snippet    `json:"definition,omitempty"`
	Callers    []Snippet   `json:"callers,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
}
