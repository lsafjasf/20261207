package version

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"flaky-evidence/internal/model"
)

const FingerprintAlgorithm = "sha256-tree-v1"

// Fingerprint hashes every source input that can change test behaviour. The
// canonical form is path, NUL, file digest, newline, in sorted path order.
func Fingerprint(moduleDir string) (string, []model.SourceFile, error) {
	root, err := filepath.Abs(moduleDir)
	if err != nil {
		return "", nil, err
	}
	files, err := sourceFiles(root)
	if err != nil {
		return "", nil, err
	}
	var canonical strings.Builder
	for _, f := range files {
		canonical.WriteString(f.Path)
		canonical.WriteByte(0)
		canonical.WriteString(f.SHA256)
		canonical.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(canonical.String()))
	return hex.EncodeToString(sum[:]), files, nil
}

func sourceFiles(root string) ([]model.SourceFile, error) {
	var files []model.SourceFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (name == ".git" || name == "artifacts" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !isSourceInput(rel) {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		files = append(files, model.SourceFile{
			Path:   rel,
			SHA256: hex.EncodeToString(sum[:]),
			Bytes:  int64(len(raw)),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

func isSourceInput(rel string) bool {
	if strings.HasSuffix(rel, ".go") || rel == "go.mod" || rel == "go.sum" {
		return true
	}
	if strings.HasPrefix(rel, "mock/") && strings.HasSuffix(rel, ".json") {
		return true
	}
	return false
}

func ShortFingerprint(fp string) string {
	if len(fp) <= 12 {
		return fp
	}
	return fp[:12]
}
