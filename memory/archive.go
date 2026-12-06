package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Archiver persists extension and cleanup records into batched JSON
// files under a directory: <dir>/<kind>-batch-NNNN.json. A batch is
// flushed once it reaches batchSize records or on Flush.
type Archiver struct {
	dir       string
	batchSize int

	mu         sync.Mutex
	pendingExt []ExtensionRecord
	pendingCln []CleanupRecord
	extSeq     int
	clnSeq     int
}

// NewArchiver creates an Archiver writing into dir.
func NewArchiver(dir string, batchSize int) (*Archiver, error) {
	if batchSize <= 0 {
		batchSize = 10
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Archiver{dir: dir, batchSize: batchSize}, nil
}

// LogExtension queues an extension record for the next batch file.
func (a *Archiver) LogExtension(r ExtensionRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pendingExt = append(a.pendingExt, r)
	if len(a.pendingExt) >= a.batchSize {
		return a.flushExtensionsLocked()
	}
	return nil
}

// LogCleanup queues a cleanup record for the next batch file.
func (a *Archiver) LogCleanup(r CleanupRecord) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pendingCln = append(a.pendingCln, r)
	if len(a.pendingCln) >= a.batchSize {
		return a.flushCleanupsLocked()
	}
	return nil
}

// Flush writes all pending records to disk.
func (a *Archiver) Flush() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.flushExtensionsLocked(); err != nil {
		return err
	}
	return a.flushCleanupsLocked()
}

func (a *Archiver) flushExtensionsLocked() error {
	if len(a.pendingExt) == 0 {
		return nil
	}
	a.extSeq++
	if err := a.writeBatch("extensions", a.extSeq, a.pendingExt); err != nil {
		return err
	}
	a.pendingExt = nil
	return nil
}

func (a *Archiver) flushCleanupsLocked() error {
	if len(a.pendingCln) == 0 {
		return nil
	}
	a.clnSeq++
	if err := a.writeBatch("cleanups", a.clnSeq, a.pendingCln); err != nil {
		return err
	}
	a.pendingCln = nil
	return nil
}

func (a *Archiver) writeBatch(kind string, seq int, records any) error {
	name := fmt.Sprintf("%s-batch-%04d.json", kind, seq)
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(a.dir, name), data, 0o644)
}
