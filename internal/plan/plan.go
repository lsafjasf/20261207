// Package plan turns validated configs plus mock-source templates into a
// write plan, renders the templates and detects conflicts with target files.
package plan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"text/template"

	"skelgen/internal/mocksource"
	"skelgen/internal/spec"
)

// Action is the planned operation for one target file.
type Action string

const (
	ActionCreate  Action = "create"
	ActionReplace Action = "replace"
	ActionSkip    Action = "skip"
	ActionBlocked Action = "blocked"
)

// PlannedFile is the fully resolved, rendered target file.
type PlannedFile struct {
	Name        string `json:"name"`
	AbsPath     string `json:"abs_path"`
	Action      Action `json:"action"`
	NewMode     uint32 `json:"new_mode"`
	NewSHA256   string `json:"new_sha256"`
	NewSize     int64  `json:"new_size"`
	OldSHA256   string `json:"old_sha256,omitempty"`
	OldSize     int64  `json:"old_size,omitempty"`
	Reason      string `json:"reason,omitempty"`
	RunNo       int64  `json:"run_no"`
	TemplateRev string `json:"template_rev"`
	Body        string `json:"-"`
}

// Snapshot is the result snapshot presented before any write happens.
type Snapshot struct {
	RunID        string              `json:"run_id"`
	CreatedAt    string              `json:"created_at"`
	Module       string              `json:"module"`
	GoVersion    string              `json:"go_version"`
	TargetDir    string              `json:"target_dir"`
	MockURL      string              `json:"mock_base_url"`
	RunCheck     mocksource.RunCheck `json:"run_check"`
	Diffs        []mocksource.Diff   `json:"diffs,omitempty"`
	Files        []PlannedFile       `json:"files"`
	Blocked      bool                `json:"blocked"`
	BlockReasons []string            `json:"block_reasons,omitempty"`
}

type renderData struct {
	Module      string
	GoVersion   string
	ServiceName string
	EnvPrefix   string
}

// Input bundles everything Build needs.
type Input struct {
	Cfg         *spec.Spec
	Templates   []mocksource.Template
	Status      mocksource.Status
	RunCheck    mocksource.RunCheck
	Diffs       []mocksource.Diff
	RunID       string
	CreatedAt   string
	ExistingSHA map[string]string
}

// Build renders all templates, checks target paths and classifies actions.
// Existing files whose hash does not match the recorded baseline are blocked;
// the engine never overwrites a target file that was modified.
func Build(in Input) (*Snapshot, error) {
	data := renderData{
		Module:      in.Cfg.Module,
		GoVersion:   in.Cfg.GoVersion,
		ServiceName: in.Cfg.ServiceName,
		EnvPrefix:   envPrefix(in.Cfg.ServiceName),
	}
	snap := &Snapshot{
		RunID:     in.RunID,
		CreatedAt: in.CreatedAt,
		Module:    in.Cfg.Module,
		GoVersion: in.Cfg.GoVersion,
		TargetDir: in.Cfg.TargetDir,
		MockURL:   in.Cfg.MockBaseURL,
		RunCheck:  in.RunCheck,
		Diffs:     in.Diffs,
	}
	for _, tpl := range in.Templates {
		pf, err := buildFile(in.Cfg, tpl, data, in.ExistingSHA)
		if err != nil {
			return nil, err
		}
		snap.Files = append(snap.Files, pf)
		if pf.Action == ActionBlocked {
			snap.Blocked = true
			snap.BlockReasons = append(snap.BlockReasons,
				fmt.Sprintf("%s: %s", pf.Name, pf.Reason))
		}
	}
	sort.Slice(snap.Files, func(i, j int) bool { return snap.Files[i].Name < snap.Files[j].Name })
	sort.Strings(snap.BlockReasons)
	return snap, nil
}

func buildFile(cfg *spec.Spec, tpl mocksource.Template, data renderData, baseline map[string]string) (PlannedFile, error) {
	full, err := SafeJoin(cfg.TargetDir, tpl.Name)
	if err != nil {
		return PlannedFile{}, fmt.Errorf("template %q: %w", tpl.Name, err)
	}
	body, err := render(tpl.Name, tpl.Body, data)
	if err != nil {
		return PlannedFile{}, fmt.Errorf("template %q: %w", tpl.Name, err)
	}
	sum := sha256.Sum256([]byte(body))
	pf := PlannedFile{
		Name:        tpl.Name,
		AbsPath:     full,
		NewMode:     cfg.MaxFileMode,
		NewSHA256:   hex.EncodeToString(sum[:]),
		NewSize:     int64(len(body)),
		Body:        body,
		RunNo:       tpl.RunNo,
		TemplateRev: tpl.RevTo,
	}
	raw, err := os.ReadFile(full)
	switch {
	case os.IsNotExist(err):
		pf.Action = ActionCreate
	case err != nil:
		return PlannedFile{}, err
	default:
		oldSum := sha256.Sum256(raw)
		pf.OldSHA256 = hex.EncodeToString(oldSum[:])
		pf.OldSize = int64(len(raw))
		switch {
		case pf.OldSHA256 == pf.NewSHA256:
			pf.Action = ActionSkip
			pf.Reason = "content already matches generated output"
		case baseline[tpl.Name] == "" || baseline[tpl.Name] != pf.OldSHA256:
			pf.Action = ActionBlocked
			pf.Reason = "target file was modified outside the manifest; refusing to overwrite"
		default:
			pf.Action = ActionReplace
			pf.Reason = "matches manifest baseline; safe to replace"
		}
	}
	return pf, nil
}

func render(name, body string, data renderData) (string, error) {
	t, err := template.New(name).Option("missingkey=error").Parse(body)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func envPrefix(service string) string {
	out := make([]rune, 0, len(service)+1)
	for _, r := range service {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			if r >= 'a' && r <= 'z' {
				r -= 'a' - 'A'
			}
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	out = append(out, '_')
	return string(out)
}
