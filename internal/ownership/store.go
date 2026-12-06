package ownership

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

var ErrNotFound = errors.New("not found")

type overrideFile struct {
	Version   int        `json:"version"`
	UpdatedAt string     `json:"updatedAt"`
	Overrides []Override `json:"overrides"`
}

type snapshotFile struct {
	Snapshots []Snapshot `json:"snapshots"`
}

// Store 把人工覆盖、有效期与重算快照按版本持久化到本地 JSON。
type Store struct {
	mu       sync.Mutex
	dir      string
	override string
	snapshot string
}

func NewStore(dir string) *Store {
	return &Store{
		dir:      dir,
		override: filepath.Join(dir, "overrides.json"),
		snapshot: filepath.Join(dir, "snapshots.json"),
	}
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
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

func readJSON[T any](path string, zero T) (T, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return zero, nil
	}
	if err != nil {
		return zero, err
	}
	if err := json.Unmarshal(data, zero); err != nil {
		return zero, err
	}
	return zero, nil
}

func (s *Store) loadOverrides() (overrideFile, error) {
	f, err := readJSON(s.override, &overrideFile{Overrides: []Override{}})
	if err != nil {
		return overrideFile{}, err
	}
	return *f, nil
}

// ListOverrides 返回全部人工覆盖（按路径、版本排序）。
func (s *Store) ListOverrides() ([]Override, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.loadOverrides()
	if err != nil {
		return nil, 0, err
	}
	sort.Slice(f.Overrides, func(i, j int) bool {
		if f.Overrides[i].Path != f.Overrides[j].Path {
			return f.Overrides[i].Path < f.Overrides[j].Path
		}
		return f.Overrides[i].Version > f.Overrides[j].Version
	})
	return f.Overrides, f.Version, nil
}

// ActiveOverride 返回某路径当前仍生效的覆盖；过期返回记录与 false。
func (s *Store) ActiveOverride(path string, now string) (Override, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.loadOverrides()
	if err != nil {
		return Override{}, false, err
	}
	var latest *Override
	for i := range f.Overrides {
		o := &f.Overrides[i]
		if o.Path == path && (latest == nil || o.Version > latest.Version) {
			latest = o
		}
	}
	if latest == nil {
		return Override{}, false, nil
	}
	active := latest.Status == "active" && latest.ExpiresAt.UTC().Format(timeLayout) > now
	return *latest, active, nil
}

// SaveOverride 写入新版本覆盖，并归档一份 overrides.v<N>.json。
func (s *Store) SaveOverride(o Override, now string) (Override, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.loadOverrides()
	if err != nil {
		return Override{}, err
	}
	f.Version++
	o.Version = f.Version
	o.Status = "active"
	f.Overrides = append(f.Overrides, o)
	f.UpdatedAt = now
	if err := writeJSONAtomic(s.override, f); err != nil {
		return Override{}, err
	}
	archive := filepath.Join(s.dir, fmt.Sprintf("overrides.v%d.json", f.Version))
	if err := writeJSONAtomic(archive, f); err != nil {
		return Override{}, err
	}
	return o, nil
}

// ExpireOverride 把过期覆盖标记为 expired（需复核）。
func (s *Store) ExpireOverride(path string, now string) (Override, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.loadOverrides()
	if err != nil {
		return Override{}, err
	}
	idx := -1
	for i := range f.Overrides {
		if f.Overrides[i].Path == path && f.Overrides[i].Status == "active" {
			if idx == -1 || f.Overrides[i].Version > f.Overrides[idx].Version {
				idx = i
			}
		}
	}
	if idx == -1 {
		return Override{}, ErrNotFound
	}
	f.Overrides[idx].Status = "expired"
	f.UpdatedAt = now
	if err := writeJSONAtomic(s.override, f); err != nil {
		return Override{}, err
	}
	return f.Overrides[idx], nil
}

// ReviewOverride 记录复核结论：renew（续期）或 reject（放弃人工覆盖）。
func (s *Store) ReviewOverride(path string, status, note, expireAt, nowTime string) (Override, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.loadOverrides()
	if err != nil {
		return Override{}, err
	}
	idx := -1
	for i := range f.Overrides {
		if f.Overrides[i].Path == path && (idx == -1 || f.Overrides[i].Version > f.Overrides[idx].Version) {
			idx = i
		}
	}
	if idx == -1 {
		return Override{}, ErrNotFound
	}
	reviewed := parseTime(nowTime)
	f.Overrides[idx].ReviewedAt = &reviewed
	f.Overrides[idx].ReviewNote = note
	switch status {
	case "renew":
		f.Overrides[idx].Status = "active"
		if expireAt != "" {
			f.Overrides[idx].ExpiresAt = parseTime(expireAt)
		}
	case "reject":
		f.Overrides[idx].Status = "rejected"
	default:
		return Override{}, fmt.Errorf("unknown review status %q", status)
	}
	f.UpdatedAt = nowTime
	if err := writeJSONAtomic(s.override, f); err != nil {
		return Override{}, err
	}
	return f.Overrides[idx], nil
}

func (s *Store) SaveSnapshot(snap Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := readJSON(s.snapshot, &snapshotFile{Snapshots: []Snapshot{}})
	if err != nil {
		return err
	}
	f.Snapshots = append(f.Snapshots, snap)
	if err := writeJSONAtomic(s.snapshot, f); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(s.dir, "snapshots", snap.ID+".json"), snap)
}

func (s *Store) Snapshots() ([]Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := readJSON(s.snapshot, &snapshotFile{Snapshots: []Snapshot{}})
	if err != nil {
		return nil, err
	}
	return f.Snapshots, nil
}

func (s *Store) Snapshot(id string) (Snapshot, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, "snapshots", id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}
