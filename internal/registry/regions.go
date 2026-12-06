package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// AddRegion creates a region on the given version and takes its first
// snapshot.
func (s *Store) AddRegion(imageID, regionID, label string, version int, r Rect, locked bool) (*Region, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	img, ok := s.images[imageID]
	if !ok {
		return nil, fmt.Errorf("%w: image %s", ErrNotFound, imageID)
	}
	if _, exists := img.Regions[regionID]; exists {
		return nil, fmt.Errorf("region %q already exists", regionID)
	}
	region := &Region{
		ID:        regionID,
		Label:     label,
		Version:   version,
		Rect:      r,
		Status:    StatusActive,
		Locked:    locked,
		UpdatedAt: time.Now().UTC(),
	}
	region.History = append(region.History, Snapshot{
		Version: version,
		Rect:    r,
		Status:  StatusActive,
		Locked:  locked,
		Reason:  "region created",
		TakenAt: time.Now().UTC(),
	})
	img.Regions[regionID] = region
	return cloneRegion(region), nil
}

// SetLock flips the lock flag while recording a snapshot.
func (s *Store) SetLock(imageID, regionID string, locked bool, reason string) (*Region, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	region, err := s.lockedRegion(imageID, regionID)
	if err != nil {
		return nil, err
	}
	region.Locked = locked
	region.UpdatedAt = time.Now().UTC()
	region.History = append(region.History, Snapshot{
		Version: region.Version,
		Rect:    region.Rect,
		Status:  region.Status,
		Locked:  locked,
		Reason:  reason,
		TakenAt: time.Now().UTC(),
	})
	return cloneRegion(region), nil
}

// ApplyRegionState is used by the rebind engine to persist a new rectangle,
// status and reason with an append-only snapshot. The old reference remains
// visible through the snapshot history; it is never overwritten silently.
func (s *Store) ApplyRegionState(imageID, regionID string, version int, r Rect, status RegionStatus, reason string) (*Region, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	region, err := s.lockedRegion(imageID, regionID)
	if err != nil {
		return nil, err
	}
	region.Version = version
	region.Rect = r
	region.Status = status
	region.LastReason = reason
	region.UpdatedAt = time.Now().UTC()
	region.History = append(region.History, Snapshot{
		Version: version,
		Rect:    r,
		Status:  status,
		Locked:  region.Locked,
		Reason:  reason,
		TakenAt: time.Now().UTC(),
	})
	return cloneRegion(region), nil
}

// ConfirmRegion records a human decision. Accepted regions become confirmed
// and active again; rejected ones stay invalid but carry the decision reason.
func (s *Store) ConfirmRegion(imageID, regionID string, accept bool, r Rect, reason string) (*Region, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	region, err := s.lockedRegion(imageID, regionID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if accept {
		region.Rect = r
		region.Status = StatusConfirmed
	} else {
		region.Status = StatusInvalid
	}
	region.LastReason = reason
	region.UpdatedAt = now
	region.History = append(region.History, Snapshot{
		Version: region.Version,
		Rect:    region.Rect,
		Status:  region.Status,
		Locked:  region.Locked,
		Reason:  reason,
		TakenAt: now,
	})
	return cloneRegion(region), nil
}

// Region fetches one region as a defensive copy.
func (s *Store) Region(imageID, regionID string) (*Region, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	img, ok := s.images[imageID]
	if !ok {
		return nil, fmt.Errorf("%w: image %s", ErrNotFound, imageID)
	}
	region, ok := img.Regions[regionID]
	if !ok {
		return nil, fmt.Errorf("%w: region %s", ErrNotFound, regionID)
	}
	return cloneRegion(region), nil
}

func (s *Store) lockedRegion(imageID, regionID string) (*Region, error) {
	img, ok := s.images[imageID]
	if !ok {
		return nil, fmt.Errorf("%w: image %s", ErrNotFound, imageID)
	}
	region, ok := img.Regions[regionID]
	if !ok {
		return nil, fmt.Errorf("%w: region %s", ErrNotFound, regionID)
	}
	return region, nil
}

// AppendFailure appends one model failure record as a JSON line.
func (s *Store) AppendFailure(rec FailureRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.RecordedAt.IsZero() {
		rec.RecordedAt = time.Now().UTC()
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.failPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(s.failPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(raw, '\n'))
	return err
}

// FailurePath exposes the JSONL location used by mock model failures.
func (s *Store) FailurePath() string { return s.failPath }
