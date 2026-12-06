package model

import (
	"encoding/json"
	"time"
)

// State is the complete service state persisted as one JSON document.
type State struct {
	Version       int64                        `json:"version"`
	Memories      map[string]*Memory           `json:"memories"`
	Tombstones    map[string]*Tombstone        `json:"tombstones"`
	References    map[string]*DerivedReference `json:"references"`
	Receipts      []*Receipt                   `json:"receipts"`
	Purges        map[string]*PurgeBatch       `json:"purges"`
	Backups       map[string]*Backup           `json:"backups"`
	Plans         map[string]*RestorePlan      `json:"plans"`
	Restores      map[string]*RestoreRecord    `json:"restores"`
	Tasks         map[string]*Task             `json:"tasks"`
	History       []*HistorySnapshot           `json:"history"`
	MockSummaries map[string]*ExpiredSummary   `json:"mock_summaries,omitempty"`
}

func NewState() *State {
	return &State{
		Memories:      map[string]*Memory{},
		Tombstones:    map[string]*Tombstone{},
		References:    map[string]*DerivedReference{},
		Purges:        map[string]*PurgeBatch{},
		Backups:       map[string]*Backup{},
		Plans:         map[string]*RestorePlan{},
		Restores:      map[string]*RestoreRecord{},
		Tasks:         map[string]*Task{},
		MockSummaries: map[string]*ExpiredSummary{},
	}
}

func (s *State) EnsureMaps() {
	if s.Memories == nil {
		s.Memories = map[string]*Memory{}
	}
	if s.Tombstones == nil {
		s.Tombstones = map[string]*Tombstone{}
	}
	if s.References == nil {
		s.References = map[string]*DerivedReference{}
	}
	if s.Purges == nil {
		s.Purges = map[string]*PurgeBatch{}
	}
	if s.Backups == nil {
		s.Backups = map[string]*Backup{}
	}
	if s.Plans == nil {
		s.Plans = map[string]*RestorePlan{}
	}
	if s.Restores == nil {
		s.Restores = map[string]*RestoreRecord{}
	}
	if s.Tasks == nil {
		s.Tasks = map[string]*Task{}
	}
	if s.MockSummaries == nil {
		s.MockSummaries = map[string]*ExpiredSummary{}
	}
}

func (s *State) AdvanceVersion() int64 {
	s.Version++
	return s.Version
}

func (s *State) Clone() *State {
	data, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	var clone State
	if err := json.Unmarshal(data, &clone); err != nil {
		panic(err)
	}
	clone.EnsureMaps()
	return &clone
}

func (s *State) LatestReceipt() *Receipt {
	if len(s.Receipts) == 0 {
		return nil
	}
	return s.Receipts[len(s.Receipts)-1]
}

func (s *State) AddReceipt(r *Receipt) {
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	s.Receipts = append(s.Receipts, r)
}
