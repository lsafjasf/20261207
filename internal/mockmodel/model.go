// Package mockmodel is a local, deterministic stand-in for a real visual
// recognition model. It never touches the network and it never overwrites
// locked regions; callers ask it to fill only the unlocked remainder.
package mockmodel

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Candidate is a proposed region plus the confidence the mock has in it.
type Candidate struct {
	Label      string  `json:"label"`
	X          int     `json:"x"`
	Y          int     `json:"y"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Confidence float64 `json:"confidence"`
}

// Request restricts recognition to an unlocked part of a version.
type Request struct {
	ImageID       string
	Version       int
	Width         int
	Height        int
	MaxCandidates int
}

// FailureRecord mirrors registry.FailureRecord without creating an import
// cycle; both serialize to the same JSONL schema.
type FailureRecord struct {
	ImageID    string    `json:"imageId"`
	Version    int       `json:"version"`
	RegionID   string    `json:"regionId,omitempty"`
	Reason     string    `json:"reason"`
	RecordedAt time.Time `json:"recordedAt"`
}

// Model is a deterministic local recognizer.
type Model struct {
	mu          sync.Mutex
	failurePath string
	// FailureRate makes some recognitions fail so tests can verify the failure
	// log. Zero disables injected failures.
	FailureRate float64
	forceFail   int
}

// NewModel creates a model that appends failure records to failurePath.
func NewModel(failurePath string) *Model {
	return &Model{failurePath: failurePath}
}

// ForceNextFailure makes the next Recognize call fail deterministically. It is
// used by tests and demos that must verify failure handling.
func (m *Model) ForceNextFailure() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forceFail++
}

// Recognize proposes candidates for unlocked image content. The seed is derived
// from image identity and version so repeated runs on the same data reproduce
// exactly the same output.
func (m *Model) Recognize(req Request, img image.Image) ([]Candidate, error) {
	if req.Width <= 0 || req.Height <= 0 {
		return nil, m.recordFailure(req, "image has no usable pixels")
	}
	m.mu.Lock()
	forced := m.forceFail > 0
	if forced {
		m.forceFail--
	}
	m.mu.Unlock()
	if forced {
		return nil, m.recordFailure(req, "forced mock recognition failure")
	}
	seed := hashSeed(fmt.Sprintf("%s#%d", req.ImageID, req.Version))
	rng := rand.New(rand.NewSource(seed))
	if rng.Float64() < m.FailureRate {
		return nil, m.recordFailure(req, "mock recognizer confidence below threshold")
	}

	max := req.MaxCandidates
	if max <= 0 {
		max = 3
	}
	labels := []string{"object", "sign", "face", "marking", "vehicle"}
	out := make([]Candidate, 0, max)
	for i := 0; i < max; i++ {
		w := 10 + rng.Intn(maxInt(10, req.Width/4))
		h := 10 + rng.Intn(maxInt(10, req.Height/4))
		x := rng.Intn(maxInt(1, req.Width-w))
		y := rng.Intn(maxInt(1, req.Height-h))
		out = append(out, Candidate{
			Label:      labels[rng.Intn(len(labels))],
			X:          x,
			Y:          y,
			Width:      w,
			Height:     h,
			Confidence: 0.55 + rng.Float64()*0.4,
		})
	}
	return out, nil
}

func (m *Model) recordFailure(req Request, reason string) error {
	rec := FailureRecord{
		ImageID:    req.ImageID,
		Version:    req.Version,
		Reason:     reason,
		RecordedAt: time.Now().UTC(),
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(m.failurePath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(m.failurePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return err
	}
	return fmt.Errorf("recognition failed: %s", reason)
}

// ReadFailures loads all recorded failure lines for verification.
func ReadFailures(path string) ([]FailureRecord, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []FailureRecord
	start := 0
	for i := 0; i <= len(raw); i++ {
		if i == len(raw) || raw[i] == '\n' {
			if i == start {
				start = i + 1
				continue
			}
			var rec FailureRecord
			if err := json.Unmarshal(raw[start:i], &rec); err != nil {
				return nil, err
			}
			out = append(out, rec)
			start = i + 1
		}
	}
	return out, nil
}

func hashSeed(s string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return int64(h.Sum64())
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
