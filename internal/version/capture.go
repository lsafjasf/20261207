package version

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"flaky-evidence/internal/model"
)

// Capture records the exact code snapshot a campaign is bound to.
func Capture(moduleDir string) (model.CodeVersion, error) {
	root, err := filepath.Abs(moduleDir)
	if err != nil {
		return model.CodeVersion{}, err
	}
	fp, files, err := Fingerprint(root)
	if err != nil {
		return model.CodeVersion{}, err
	}
	cv := model.CodeVersion{
		GitSHA:               gitSHA(root),
		GitDirty:             gitDirty(root),
		Fingerprint:          fp,
		FingerprintAlgorithm: FingerprintAlgorithm,
		GoVersion:            runtime.Version(),
		ModuleDir:            root,
		CapturedAt:           time.Now().UTC(),
		SourceFiles:          files,
	}
	return cv, nil
}

func gitSHA(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func gitDirty(dir string) bool {
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) != ""
}

// Compare reports whether an archived conclusion has expired relative to the
// currently checked-out code.
func Compare(archived, current model.CodeVersion) (stale bool, reason string) {
	if archived.Fingerprint == "" {
		return true, "archived campaign has no code fingerprint"
	}
	if current.Fingerprint == "" {
		return true, "current code fingerprint is unavailable"
	}
	if archived.Fingerprint != current.Fingerprint {
		return true, "code fingerprint changed: archived " + ShortFingerprint(archived.Fingerprint) +
			", current " + ShortFingerprint(current.Fingerprint) + "; previous conclusion expired"
	}
	return false, "archived conclusion is bound to the current code fingerprint"
}
