package memoryexport

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
)

const (
	maxPackageBytes   = 32 << 20
	maxPackageFiles   = 256
	maxFileBytes      = 32 << 20
	maxTotalBytes     = 64 << 20
	maxManifestBytes  = 1 << 20
	maxRecordsPerFile = 10000
)

type parsedPackage struct {
	Manifest Manifest
	Files    map[string][]byte
}

func readPackage(payload []byte) (*parsedPackage, error) {
	if len(payload) == 0 {
		return nil, apiError("package_empty", "import package is empty", 400)
	}
	if len(payload) > maxPackageBytes {
		return nil, apiError("package_too_large", "import package exceeds 32 MiB limit", 413)
	}
	reader, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return nil, apiError("package_invalid", "import package is not a valid ZIP archive", 400)
	}
	if len(reader.File) == 0 || len(reader.File) > maxPackageFiles {
		return nil, apiError("package_file_count", "import package has an invalid number of files", 400)
	}
	files := make(map[string][]byte, len(reader.File))
	var totalBytes int64
	for _, entry := range reader.File {
		if entry.FileInfo().IsDir() {
			if entry.Name == "" || strings.Contains(entry.Name, "..") || strings.HasPrefix(entry.Name, "/") {
				return nil, apiError("package_path_invalid", fmt.Sprintf("unsafe package path %q", entry.Name), 400)
			}
			continue
		}
		name := path.Clean(strings.ReplaceAll(entry.Name, "\\", "/"))
		if name != entry.Name || !validPackagePath(name) {
			return nil, apiError("package_path_invalid", fmt.Sprintf("unsafe package path %q", entry.Name), 400)
		}
		if _, exists := files[name]; exists {
			return nil, apiError("package_path_duplicate", fmt.Sprintf("duplicate package path %q", name), 400)
		}
		limit := int64(maxFileBytes)
		if name == "manifest.json" {
			limit = maxManifestBytes
		}
		content, err := readZipEntry(entry, limit)
		if err != nil {
			return nil, err
		}
		totalBytes += int64(len(content))
		if totalBytes > maxTotalBytes {
			return nil, apiError("package_too_large", "import package exceeds 64 MiB uncompressed limit", 413)
		}
		files[name] = content
	}

	manifestPayload, ok := files["manifest.json"]
	if !ok {
		return nil, apiError("manifest_missing", "manifest.json is required", 400)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestPayload, &manifest); err != nil {
		return nil, apiError("manifest_invalid", "manifest.json is invalid", 400)
	}
	if !strings.HasPrefix(manifest.SchemaVersion, "memory-export/") {
		return nil, apiError("schema_unsupported", "manifest schema_version is unsupported", 400)
	}
	if manifest.TenantID == "" || manifest.Purpose == "" || manifest.PackageID == "" {
		return nil, apiError("manifest_incomplete", "manifest is missing tenant_id, purpose or package_id", 400)
	}
	if err := validatePurpose(manifest.Purpose); err != nil {
		return nil, err
	}
	for _, file := range manifest.Files {
		if !validPackagePath(file.Path) {
			return nil, apiError("package_path_invalid", fmt.Sprintf("unsafe manifest path %q", file.Path), 400)
		}
		content, ok := files[file.Path]
		if !ok {
			return nil, apiError("package_file_missing", fmt.Sprintf("manifest file %q is missing", file.Path), 400)
		}
		if digestBytes(content) != file.SHA256 {
			return nil, apiError("package_checksum_mismatch", fmt.Sprintf("checksum mismatch for %q", file.Path), 400)
		}
	}
	return &parsedPackage{Manifest: manifest, Files: files}, nil
}

func readZipEntry(entry *zip.File, limit int64) ([]byte, error) {
	if entry.UncompressedSize64 > uint64(limit) {
		return nil, apiError("package_file_too_large", fmt.Sprintf("package file %q exceeds size limit", entry.Name), 413)
	}
	reader, err := entry.Open()
	if err != nil {
		return nil, apiError("package_file_invalid", fmt.Sprintf("cannot read package file %q", entry.Name), 400)
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, apiError("package_file_invalid", fmt.Sprintf("cannot read package file %q", entry.Name), 400)
	}
	if int64(len(content)) > limit {
		return nil, apiError("package_file_too_large", fmt.Sprintf("package file %q exceeds size limit", entry.Name), 413)
	}
	return content, nil
}

func validPackagePath(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, "/") {
		return false
	}
	if path.IsAbs(name) || strings.Contains(name, "..") {
		return false
	}
	return strings.HasSuffix(name, ".json")
}

func decodeFile[T any](payload []byte) (ExportFile[T], error) {
	var file ExportFile[T]
	if err := json.Unmarshal(payload, &file); err != nil {
		return ExportFile[T]{}, apiError("package_json_invalid", "package JSON is invalid", 400)
	}
	if len(file.Records) > maxRecordsPerFile {
		return ExportFile[T]{}, apiError("package_records_too_many", "package file contains too many records", 413)
	}
	return file, nil
}
