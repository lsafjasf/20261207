package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store keeps all state in memory and persists the unified legend and
// export run history to JSON files.
type Store struct {
	mu         sync.Mutex
	dir        string
	seq        int
	drawings   map[string]*Drawing
	detections map[string]*Detection
	batches    map[string]*Batch
	legend     []LegendEntry
	runs       []ExportRun
}

func NewStore(dir string) *Store {
	return &Store{
		dir:        dir,
		drawings:   map[string]*Drawing{},
		detections: map[string]*Detection{},
		batches:    map[string]*Batch{},
	}
}

func (s *Store) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%06d", prefix, s.seq)
}

func (s *Store) legendPath() string { return filepath.Join(s.dir, "legend.json") }
func (s *Store) runsPath() string   { return filepath.Join(s.dir, "runs.json") }

// Load restores legend and run history from disk if present.
func (s *Store) Load() error {
	if data, err := os.ReadFile(s.legendPath()); err == nil {
		if err := json.Unmarshal(data, &s.legend); err != nil {
			return fmt.Errorf("load legend: %w", err)
		}
	}
	if data, err := os.ReadFile(s.runsPath()); err == nil {
		if err := json.Unmarshal(data, &s.runs); err != nil {
			return fmt.Errorf("load runs: %w", err)
		}
	}
	return nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) saveLegendLocked() error { return writeJSON(s.legendPath(), s.legend) }
func (s *Store) saveRunsLocked() error   { return writeJSON(s.runsPath(), s.runs) }

// --- drawings ---

func (s *Store) CreateDrawing(name string) Drawing {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := &Drawing{ID: s.nextID("dwg"), Name: name, Version: 1, CreatedAt: time.Now()}
	s.drawings[d.ID] = d
	return *d
}

var ErrDrawingNotFound = errors.New("drawing not found")

// ReplaceDrawing bumps the version and marks every detection from older
// versions as stale: their coordinates no longer apply.
func (s *Store) ReplaceDrawing(id string) (Drawing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.drawings[id]
	if !ok {
		return Drawing{}, ErrDrawingNotFound
	}
	d.Version++
	for _, det := range s.detections {
		if det.DrawingID == id && det.DrawingVersion < d.Version {
			det.Stale = true
		}
	}
	return *d, nil
}

func (s *Store) GetDrawing(id string) (Drawing, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.drawings[id]
	if !ok {
		return Drawing{}, false
	}
	return *d, true
}

// --- detections ---

func (s *Store) AddDetections(dets []Detection) []Detection {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Detection, len(dets))
	for i, d := range dets {
		det := d
		s.detections[det.ID] = &det
		out[i] = det
	}
	return out
}

func (s *Store) ListDetections(drawingID string) []Detection {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Detection
	for _, d := range s.detections {
		if drawingID == "" || d.DrawingID == drawingID {
			out = append(out, *d)
		}
	}
	return out
}
