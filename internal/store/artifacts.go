package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"redaction-gateway/internal/domain"
)

func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Store) SaveOriginal(caseID, extension string, data []byte) (string, string, error) {
	extension = normalizeExtension(extension)
	path := filepath.Join(s.originalsDir, caseID+extension)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", "", err
	}
	return path, SHA256Hex(data), nil
}

func (s *Store) ReadFile(path string) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("artifact path is empty")
	}
	return os.ReadFile(path)
}

func (s *Store) SaveRedactionArtifact(manifest *domain.RedactionManifest, png []byte) (string, string, error) {
	if manifest == nil {
		return "", "", fmt.Errorf("manifest is required")
	}
	directory := filepath.Join(s.safeDir, manifest.CaseID)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", "", err
	}
	imagePath := filepath.Join(directory, manifest.ID+".png")
	manifestPath := filepath.Join(directory, manifest.ID+".manifest.json")
	if err := os.WriteFile(imagePath, png, 0o644); err != nil {
		return "", "", err
	}
	manifest.SafePath = imagePath
	manifest.ManifestPath = manifestPath
	if err := WriteJSONAtomic(manifestPath, manifest); err != nil {
		return imagePath, "", err
	}
	return imagePath, manifestPath, nil
}

func (s *Store) OriginalPath(caseID string, extension string) string {
	return filepath.Join(s.originalsDir, caseID+normalizeExtension(extension))
}

func normalizeExtension(extension string) string {
	extension = strings.ToLower(strings.TrimSpace(extension))
	if extension == "" {
		return ".png"
	}
	if !strings.HasPrefix(extension, ".") {
		extension = "." + extension
	}
	return extension
}
