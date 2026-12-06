package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"skelgen/internal/plan"
	"skelgen/internal/spec"
)

// Options controls an Apply run.
type Options struct {
	Revision     string
	StatusRunNo  int64
	RunCheckText string
	SnapshotPath string
	BuildVerify  bool
	// SimulateFailAfter injects a failure after N writes (0 disables it).
	SimulateFailAfter int
}

// Apply writes all non-skip files in snapshot. On any failure every file
// created by this run is removed and replaced files are restored from the
// pre-write backup, leaving the target exactly as it was.
func Apply(ctx context.Context, cfg *spec.Spec, snap *plan.Snapshot, opts Options) (*Manifest, error) {
	if snap.Blocked {
		return nil, fmt.Errorf("generation blocked by modified target files:\n  - %s",
			joinReasons(snap.BlockReasons))
	}
	if err := os.MkdirAll(cfg.TargetDir, os.FileMode(cfg.MaxDirMode)); err != nil {
		return nil, fmt.Errorf("create target dir: %w", err)
	}
	tx, err := beginTx(cfg)
	if err != nil {
		return nil, err
	}
	written := 0
	for i := range snap.Files {
		pf := &snap.Files[i]
		if pf.Action == plan.ActionSkip || pf.Action == plan.ActionBlocked {
			continue
		}
		if err := tx.write(pf); err != nil {
			tx.rollback()
			return nil, fmt.Errorf("write %q failed: %w (rolled back)", pf.Name, err)
		}
		written++
		if opts.SimulateFailAfter > 0 && written == opts.SimulateFailAfter {
			tx.rollback()
			return nil, fmt.Errorf("simulated failure after %d write(s); rolled back", written)
		}
	}
	if opts.BuildVerify {
		if err := verifyBuild(ctx, cfg.TargetDir); err != nil {
			tx.rollback()
			return nil, fmt.Errorf("generated service failed build verification: %w (rolled back)", err)
		}
	}
	manifest := buildManifest(cfg, snap, opts, tx)
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		tx.rollback()
		return nil, err
	}
	if err := writeAtomic(ManifestPath(cfg.TargetDir), append(raw, '\n'), 0o600); err != nil {
		tx.rollback()
		return nil, fmt.Errorf("write manifest: %w (rolled back)", err)
	}
	if opts.SnapshotPath != "" {
		if err := SaveSnapshot(opts.SnapshotPath, snap); err != nil {
			tx.rollback()
			return nil, err
		}
	}
	return manifest, nil
}

type txWrite struct {
	path       string
	oldExisted bool
	oldContent []byte
	oldMode    os.FileMode
	created    bool
}

type tx struct {
	cfg    *spec.Spec
	writes []txWrite
	byName map[string]txWrite
}

func beginTx(cfg *spec.Spec) (*tx, error) {
	for _, part := range splitParts(cfg.TargetDir) {
		info, err := os.Lstat(part)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("target path %q contains a symlink; refusing to write", part)
		}
	}
	return &tx{cfg: cfg, byName: map[string]txWrite{}}, nil
}

func (t *tx) write(pf *plan.PlannedFile) error {
	rec := txWrite{path: pf.AbsPath}
	if info, err := os.Lstat(pf.AbsPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to write through symlink")
		}
		old, err := os.ReadFile(pf.AbsPath)
		if err != nil {
			return err
		}
		rec.oldExisted = true
		rec.oldContent = old
		rec.oldMode = info.Mode()
	} else if !os.IsNotExist(err) {
		return err
	} else {
		rec.created = true
	}
	if err := writeAtomic(pf.AbsPath, []byte(pf.Body), os.FileMode(pf.NewMode)); err != nil {
		return err
	}
	t.writes = append(t.writes, rec)
	t.byName[pf.Name] = rec
	return nil
}

// rollback undoes every write in reverse order. New files are deleted;
// replaced files get their exact old bytes and mode back.
func (t *tx) rollback() {
	for i := len(t.writes) - 1; i >= 0; i-- {
		rec := t.writes[i]
		if rec.created {
			_ = os.Remove(rec.path)
			continue
		}
		_ = writeAtomic(rec.path, rec.oldContent, rec.oldMode)
	}
}

func buildManifest(cfg *spec.Spec, snap *plan.Snapshot, opts Options, t *tx) *Manifest {
	m := &Manifest{
		Version:   1,
		RunID:     snap.RunID,
		CreatedAt: snap.CreatedAt,
		Source: Source{
			MockBaseURL: cfg.MockBaseURL,
			Revision:    opts.Revision,
		},
		GoVersion: cfg.GoVersion,
		Module:    cfg.Module,
		StatusRun: opts.StatusRunNo,
		RunCheck:  opts.RunCheckText,
		Entries:   map[string]Entry{},
	}
	for _, pf := range snap.Files {
		entry := Entry{
			Name:        pf.Name,
			Action:      string(pf.Action),
			NewSHA256:   pf.NewSHA256,
			OldSHA256:   pf.OldSHA256,
			Mode:        pf.NewMode,
			TemplateRev: pf.TemplateRev,
			RunNo:       pf.RunNo,
		}
		if rec, ok := t.byName[pf.Name]; ok && rec.oldExisted {
			entry.OldExisted = true
			entry.OldContent = string(rec.oldContent)
		}
		m.Entries[pf.Name] = entry
	}
	return m
}

func verifyBuild(ctx context.Context, dir string) error {
	out, err := os.MkdirTemp("", "skelgen-build-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(out)
	cmd := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(out, "service"), ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, stderr.String())
	}
	return nil
}

// SaveSnapshot writes the run snapshot JSON for evidence.
func SaveSnapshot(path string, snap *plan.Snapshot) error {
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeAtomic(path, append(raw, '\n'), 0o644)
}

func joinReasons(reasons []string) string {
	out := ""
	for i, r := range reasons {
		if i > 0 {
			out += "\n  - "
		}
		out += r
	}
	return out
}

func splitParts(root string) []string {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil
	}
	var parts []string
	cur := abs
	for cur != filepath.Dir(cur) {
		parts = append(parts, cur)
		cur = filepath.Dir(cur)
	}
	return parts
}

// FailAfterFromEnv reads the injected-failure knob for demos.
func FailAfterFromEnv() int {
	if v := os.Getenv("SKELGEN_SIMULATE_FAIL_AFTER"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return 0
}
