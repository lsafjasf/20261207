package persist

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Store struct {
	dir string
	now func() time.Time
}

func New(dir string) *Store {
	return &Store{dir: dir, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Store) SnapshotPath() string {
	return filepath.Join(s.dir, "migration-snapshots.json")
}

func (s *Store) RollbackPath() string {
	return filepath.Join(s.dir, "rollback-points.json")
}

func (s *Store) SaveSnapshot(record SnapshotRecord) (SnapshotRecord, error) {
	file, err := s.loadSnapshots()
	if err != nil {
		return SnapshotRecord{}, err
	}
	records := dedupeSnapshots(file.Records)
	found := false
	for _, existing := range records {
		if existing.DedupeKey == record.DedupeKey {
			record = existing
			found = true
			break
		}
	}
	if !found {
		records = append(records, record)
	}
	records = dedupeSnapshots(records)
	sortSnapshots(records)
	file.FormatVersion = FormatVersion
	file.UpdatedAt = s.now()
	file.Records = records
	if err := s.writeJSON(s.SnapshotPath(), file); err != nil {
		return SnapshotRecord{}, err
	}
	return record, nil
}

func (s *Store) SaveRollback(record RollbackRecord) (RollbackRecord, error) {
	file, err := s.loadRollbacks()
	if err != nil {
		return RollbackRecord{}, err
	}
	records := dedupeRollbacks(file.Records)
	found := false
	for _, existing := range records {
		if existing.DedupeKey == record.DedupeKey {
			record = existing
			found = true
			break
		}
	}
	if !found {
		records = append(records, record)
	}
	records = dedupeRollbacks(records)
	sortRollbacks(records)
	file.FormatVersion = FormatVersion
	file.UpdatedAt = s.now()
	file.Records = records
	if err := s.writeJSON(s.RollbackPath(), file); err != nil {
		return RollbackRecord{}, err
	}
	return record, nil
}

func (s *Store) loadSnapshots() (SnapshotFile, error) {
	var file SnapshotFile
	err := readJSON(s.SnapshotPath(), &file)
	if errors.Is(err, os.ErrNotExist) {
		return SnapshotFile{FormatVersion: FormatVersion, Records: []SnapshotRecord{}}, nil
	}
	return file, err
}

func (s *Store) loadRollbacks() (RollbackFile, error) {
	var file RollbackFile
	err := readJSON(s.RollbackPath(), &file)
	if errors.Is(err, os.ErrNotExist) {
		return RollbackFile{FormatVersion: FormatVersion, Records: []RollbackRecord{}}, nil
	}
	return file, err
}

func (s *Store) writeJSON(path string, value any) error {
	return WriteJSON(path, value)
}

func dedupeSnapshots(records []SnapshotRecord) []SnapshotRecord {
	index := make(map[string]int, len(records))
	result := make([]SnapshotRecord, 0, len(records))
	for _, record := range records {
		key := record.DedupeKey
		if key == "" {
			key = record.ID
		}
		if existing, exists := index[key]; exists {
			result[existing] = record
			continue
		}
		index[key] = len(result)
		result = append(result, record)
	}
	return result
}

func dedupeRollbacks(records []RollbackRecord) []RollbackRecord {
	index := make(map[string]int, len(records))
	result := make([]RollbackRecord, 0, len(records))
	for _, record := range records {
		key := record.DedupeKey
		if key == "" {
			key = record.ID
		}
		if existing, exists := index[key]; exists {
			result[existing] = record
			continue
		}
		index[key] = len(result)
		result = append(result, record)
	}
	return result
}

func sortSnapshots(records []SnapshotRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].CreatedAt.Equal(records[j].CreatedAt) {
			return records[i].ID < records[j].ID
		}
		return records[i].CreatedAt.Before(records[j].CreatedAt)
	})
}

func sortRollbacks(records []RollbackRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].CreatedAt.Equal(records[j].CreatedAt) {
			return records[i].ID < records[j].ID
		}
		return records[i].CreatedAt.Before(records[j].CreatedAt)
	})
}

func readJSON(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := json.NewDecoder(f).Decode(dst); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func WriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		return err
	}
	return nil
}
