// Package persistence durably stores task-memory snapshots. Each file is a
// versioned envelope with a SHA-256 checksum so a restart can validate
// recovered data before delivering it anywhere.
package persistence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"taskmemory/internal/memory"
)

// EnvelopeVersion identifies the on-disk envelope revision.
const EnvelopeVersion = 1

// Envelope wraps the snapshot with checksum metadata.
type Envelope struct {
	EnvelopeVersion int             `json:"envelope_version"`
	SchemaVersion   int             `json:"schema_version"`
	SavedAt         time.Time       `json:"saved_at"`
	Checksum        string          `json:"checksum"`
	Payload         memory.Snapshot `json:"payload"`
}

// checksumBody is the canonical bytes that are hashed. The checksum field
// itself is excluded so verification does not feed itself.
type checksumBody struct {
	EnvelopeVersion int             `json:"envelope_version"`
	SchemaVersion   int             `json:"schema_version"`
	SavedAt         time.Time       `json:"saved_at"`
	Payload         memory.Snapshot `json:"payload"`
}

// ErrChecksum means the persisted data failed integrity validation.
var ErrChecksum = errors.New("checksum mismatch: recovered data is corrupt")

// ErrVersion means the persisted schema/envelope revision is unsupported.
var ErrVersion = errors.New("unsupported persisted version")

// Store reads and writes snapshot files atomically.
type Store struct {
	path string
	now  func() time.Time
}

// NewStore binds a checkpoint file path.
func NewStore(path string, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{path: path, now: now}
}

func checksumOf(b checksumBody) (string, error) {
	raw, err := json.Marshal(b)
	if err != nil {
		return "", fmt.Errorf("marshal checksum body: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Save writes the snapshot via a temp file and an atomic rename.
func (s *Store) Save(snap *memory.Snapshot) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	body := checksumBody{
		EnvelopeVersion: EnvelopeVersion,
		SchemaVersion:   memory.SchemaVersion,
		SavedAt:         s.now(),
		Payload:         *snap,
	}
	sum, err := checksumOf(body)
	if err != nil {
		return err
	}
	env := Envelope{
		EnvelopeVersion: body.EnvelopeVersion,
		SchemaVersion:   body.SchemaVersion,
		SavedAt:         body.SavedAt,
		Checksum:        sum,
		Payload:         body.Payload,
	}
	raw, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("write temp checkpoint: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("rename checkpoint: %w", err)
	}
	return nil
}

// Load reads and validates the checkpoint, returning ErrChecksum on tampering.
func (s *Store) Load() (*memory.Snapshot, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read checkpoint: %w", err)
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("parse envelope: %w", err)
	}
	if env.EnvelopeVersion != EnvelopeVersion || env.SchemaVersion != memory.SchemaVersion {
		return nil, fmt.Errorf("%w: envelope=%d schema=%d",
			ErrVersion, env.EnvelopeVersion, env.SchemaVersion)
	}
	body := checksumBody{
		EnvelopeVersion: env.EnvelopeVersion,
		SchemaVersion:   env.SchemaVersion,
		SavedAt:         env.SavedAt,
		Payload:         env.Payload,
	}
	want, err := checksumOf(body)
	if err != nil {
		return nil, err
	}
	if want != env.Checksum {
		return nil, fmt.Errorf("%w: want=%s got=%s", ErrChecksum, want, env.Checksum)
	}
	snap := env.Payload
	return &snap, nil
}

// Path exposes the checkpoint location.
func (s *Store) Path() string { return s.path }
