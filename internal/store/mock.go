package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"sdkdep/internal/model"
	"sdkdep/internal/unknown"
)

// MockStore reads all input evidence from the local filesystem. There is no
// network dependency: call samples and project metadata come from JSON files
// that stand in for the multi-version telemetry pipeline.
type MockStore struct {
	Root    string
	Pending *StateStore
}

func NewMockStore(root string, pending *StateStore) *MockStore {
	return &MockStore{Root: root, Pending: pending}
}

func (m *MockStore) readJSON(rel string, target any) ([]unknown.Hit, error) {
	path := filepath.Join(m.Root, rel)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", rel, err)
	}

	raw := make(map[string]json.RawMessage)
	_ = json.Unmarshal(data, &raw)

	hits, err := unknown.Decode(data, target)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", rel, err)
	}
	return hits, nil
}

func (m *MockStore) Catalog() ([]model.DeprecatedItem, error) {
	var items []model.DeprecatedItem
	if _, err := m.readJSON("catalog/deprecated.json", &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (m *MockStore) Projects() ([]model.Project, error) {
	var projects []model.Project
	if _, err := m.readJSON("mock/projects.json", &projects); err != nil {
		return nil, err
	}
	return projects, nil
}

// CallSamples returns multi-version call samples. Every unrecognized field in
// a sample is appended to the pending review store with the full raw record;
// nothing is discarded.
func (m *MockStore) CallSamples() ([]model.VersionSample, error) {
	path := filepath.Join(m.Root, "mock/call_samples.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read mock/call_samples.json: %w", err)
	}

	var rawSamples []map[string]any
	if err := json.Unmarshal(data, &rawSamples); err != nil {
		return nil, fmt.Errorf("decode raw samples: %w", err)
	}

	var samples []model.VersionSample
	for _, raw := range rawSamples {
		recordData, err := json.Marshal(raw)
		if err != nil {
			return nil, err
		}
		var sample model.VersionSample
		hits, err := unknown.Decode(recordData, &sample)
		if err != nil {
			return nil, fmt.Errorf("decode sample: %w", err)
		}
		samples = append(samples, sample)

		for _, hit := range hits {
			pending := model.PendingField{
				ID:        "pf-" + sample.SampleID + "-" + sanitize(hit.FieldPath),
				Source:    "mock/call_samples.json",
				RecordID:  sample.SampleID,
				FieldPath: hit.FieldPath,
				Value:     hit.Value,
				RawRecord: raw,
				Status:    "pending_confirmation",
				FoundAt:   m.Pending.Now(),
			}
			if err := m.Pending.AddPending(pending); err != nil {
				return nil, err
			}
		}
	}

	for i := range samples {
		samples[i].Unknown = collectUnknown(rawSamples[i], samples[i])
	}
	return samples, nil
}

func collectUnknown(raw map[string]any, sample model.VersionSample) map[string]any {
	known := map[string]bool{
		"sampleId": true, "projectId": true, "sdkVersion": true,
		"goVersion": true, "callVolume": true, "observedAt": true,
	}
	out := map[string]any{}
	for key, value := range raw {
		if !known[key] {
			out[key] = value
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sanitize(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			out = append(out, c)
		default:
			out = append(out, '-')
		}
	}
	return string(out)
}
