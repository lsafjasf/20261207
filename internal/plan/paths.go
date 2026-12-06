package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SafeJoin joins root with a clean relative name and guarantees the result
// stays inside root. Absolute names, ".." segments and symlinked parents are
// rejected so generated writes cannot escape the permission boundary.
func SafeJoin(root, name string) (string, error) {
	if name == "" || filepath.IsAbs(name) {
		return "", fmt.Errorf("path %q must be relative", name)
	}
	clean := filepath.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the target directory", name)
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	full := filepath.Join(rootAbs, clean)
	rel, err := filepath.Rel(rootAbs, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the target directory", name)
	}
	if err := rejectSymlinkParents(rootAbs, full); err != nil {
		return "", err
	}
	return full, nil
}

func rejectSymlinkParents(rootAbs, full string) error {
	cur := rootAbs
	remaining := strings.TrimPrefix(full, rootAbs)
	for _, part := range strings.Split(filepath.ToSlash(remaining), "/") {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink %q is not allowed inside the target boundary", cur)
		}
	}
	return nil
}
