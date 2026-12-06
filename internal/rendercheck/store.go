package rendercheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ErrSnapshotExists = errors.New("snapshot already exists")
	snapshotIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,180}$`)
)

type SnapshotSummary struct {
	ID              string    `json:"id"`
	RunID           string    `json:"runId"`
	RunNumber       int       `json:"runNumber"`
	ComponentID     string    `json:"componentId"`
	DeviceID        string    `json:"deviceId"`
	Caller          string    `json:"caller"`
	CreatedAt       time.Time `json:"createdAt"`
	Differences     int       `json:"differences"`
	IssueScreenshot string    `json:"issueScreenshot"`
}

type Store struct {
	root      string
	statePath string
	snapDir   string
}

func NewStore(root string) (*Store, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("data directory is required")
	}
	snapDir := filepath.Join(root, "snapshots")
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		return nil, fmt.Errorf("create snapshot directory: %w", err)
	}
	return &Store{
		root:      root,
		statePath: filepath.Join(root, "state.json"),
		snapDir:   snapDir,
	}, nil
}

func (s *Store) LoadState() (*State, error) {
	raw, err := os.ReadFile(s.statePath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fs.ErrNotExist
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	return &state, nil
}

func (s *Store) SaveState(state State) error {
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	raw = append(raw, '\n')
	if err := writeAtomic(s.statePath, raw); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	return nil
}

func (s *Store) SaveSnapshot(snapshot Snapshot) error {
	if !snapshotIDPattern.MatchString(snapshot.ID) {
		return fmt.Errorf("unsafe snapshot id %q", snapshot.ID)
	}
	raw, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("encode snapshot: %w", err)
	}
	raw = append(raw, '\n')
	finalPath := filepath.Join(s.snapDir, snapshot.ID+".json")
	if _, err := os.Stat(finalPath); err == nil {
		return ErrSnapshotExists
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat snapshot: %w", err)
	}

	tmp, err := os.CreateTemp(s.snapDir, ".snapshot-*.tmp")
	if err != nil {
		return fmt.Errorf("create snapshot temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write snapshot temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close snapshot temp file: %w", err)
	}
	// Link is an atomic create-if-absent operation, so snapshots stay immutable.
	if err := os.Link(tmpPath, finalPath); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrSnapshotExists
		}
		return fmt.Errorf("publish snapshot: %w", err)
	}
	return nil
}

func (s *Store) ReadSnapshot(id string) ([]byte, error) {
	if !snapshotIDPattern.MatchString(id) {
		return nil, fs.ErrNotExist
	}
	raw, err := os.ReadFile(filepath.Join(s.snapDir, id+".json"))
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (s *Store) ListSnapshots() ([]SnapshotSummary, error) {
	entries, err := os.ReadDir(s.snapDir)
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}
	items := make([]SnapshotSummary, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.snapDir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read snapshot %s: %w", entry.Name(), err)
		}
		var snapshot Snapshot
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			return nil, fmt.Errorf("decode snapshot %s: %w", entry.Name(), err)
		}
		items = append(items, SnapshotSummary{
			ID:              snapshot.ID,
			RunID:           snapshot.RunID,
			RunNumber:       snapshot.RunNumber,
			ComponentID:     snapshot.ComponentID,
			DeviceID:        snapshot.DeviceID,
			Caller:          snapshot.Source.Caller,
			CreatedAt:       snapshot.CreatedAt,
			Differences:     len(snapshot.Differences),
			IssueScreenshot: snapshot.IssueScreenshot.URL,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].RunNumber != items[j].RunNumber {
			return items[i].RunNumber > items[j].RunNumber
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	return nil
}
