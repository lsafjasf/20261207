package registry

import "time"

// RegionStatus marks whether a region is usable, pending human review or dead.
type RegionStatus string

const (
	StatusActive    RegionStatus = "active"
	StatusInvalid   RegionStatus = "invalid"
	StatusConfirmed RegionStatus = "confirmed"
)

// Rect is the registry-level copy of imaging.Rect so stored data does not
// depend on implementation packages.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Region is an annotated rectangle bound to one version of an image.
type Region struct {
	ID         string       `json:"id"`
	Label      string       `json:"label"`
	Version    int          `json:"version"`
	Rect       Rect         `json:"rect"`
	Status     RegionStatus `json:"status"`
	Locked     bool         `json:"locked"`
	History    []Snapshot   `json:"history"`
	LastReason string       `json:"lastReason,omitempty"`
	UpdatedAt  time.Time    `json:"updatedAt"`
}

// Snapshot freezes one region state. Snapshots are append-only and make every
// drift, invalidation and manual confirmation traceable.
type Snapshot struct {
	Version int          `json:"version"`
	Rect    Rect         `json:"rect"`
	Status  RegionStatus `json:"status"`
	Locked  bool         `json:"locked"`
	Reason  string       `json:"reason"`
	TakenAt time.Time    `json:"takenAt"`
}

// Version describes one stored encoding of an image.
type Version struct {
	Number      int       `json:"number"`
	ContentHash string    `json:"contentHash"`
	Perceptual  uint64    `json:"perceptualHash"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	Format      string    `json:"format"`
	DerivedFrom int       `json:"derivedFrom"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Image aggregates versions and regions under a stable logical image ID.
type Image struct {
	ID       string             `json:"id"`
	Versions map[int]*Version   `json:"versions"`
	Regions  map[string]*Region `json:"regions"`
	NextVer  int                `json:"nextVersion"`
}

// StoreFile is the on-disk JSON layout of the registry.
type StoreFile struct {
	Images map[string]*Image `json:"images"`
}

// FailureRecord documents a model re-identification failure so tests and
// operators can review what the mock could not recognize.
type FailureRecord struct {
	ImageID    string    `json:"imageId"`
	Version    int       `json:"version"`
	RegionID   string    `json:"regionId,omitempty"`
	Reason     string    `json:"reason"`
	RecordedAt time.Time `json:"recordedAt"`
}
