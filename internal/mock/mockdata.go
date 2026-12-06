// Package mock loads cross-modal sample assets from a local JSON fixture.
package mock

import (
	"encoding/json"
	"fmt"
	"os"

	"multimodal-search/internal/model"
)

// Asset is one local mock material file together with its anchored evidence.
type Asset struct {
	ID       string           `json:"id"`
	Modality model.Modality   `json:"modality"`
	Name     string           `json:"name"`
	Evidence []model.Evidence `json:"evidence"`
}

// Association is a curated cross-modal link seeded by the mock fixture.
type Association struct {
	ID          string   `json:"id"`
	Term        string   `json:"term"`
	Basis       string   `json:"basis"`
	Confidence  float64  `json:"confidence"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// fileShape mirrors the on-disk mock_samples.json layout.
type fileShape struct {
	Schema       int           `json:"schema"`
	Assets       []Asset       `json:"assets"`
	Associations []Association `json:"associations"`
}

// Corpus is the validated in-memory view of the local mock fixture.
type Corpus struct {
	Schema       int
	Assets       []Asset
	Associations []Association
}

// Load reads and validates the mock fixture at path. No network access occurs.
func Load(path string) (*Corpus, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read mock fixture: %w", err)
	}

	var shape fileShape
	if err := json.Unmarshal(raw, &shape); err != nil {
		return nil, fmt.Errorf("parse mock fixture: %w", err)
	}

	corpus := &Corpus{Schema: shape.Schema, Assets: shape.Assets, Associations: shape.Associations}
	if err := corpus.validate(); err != nil {
		return nil, fmt.Errorf("invalid mock fixture: %w", err)
	}
	return corpus, nil
}

func (c *Corpus) validate() error {
	assetIDs := make(map[string]struct{}, len(c.Assets))
	evidenceOwners := make(map[string]model.Modality)

	for _, asset := range c.Assets {
		if asset.ID == "" {
			return fmt.Errorf("asset without id")
		}
		if _, dup := assetIDs[asset.ID]; dup {
			return fmt.Errorf("duplicate asset id %q", asset.ID)
		}
		assetIDs[asset.ID] = struct{}{}
		if !asset.Modality.Valid() {
			return fmt.Errorf("asset %q has unknown modality %q", asset.ID, asset.Modality)
		}
		if len(asset.Evidence) == 0 {
			return fmt.Errorf("asset %q has no evidence", asset.ID)
		}
		for _, ev := range asset.Evidence {
			if ev.ID == "" {
				return fmt.Errorf("asset %q contains evidence without id", asset.ID)
			}
			if _, dup := evidenceOwners[ev.ID]; dup {
				return fmt.Errorf("duplicate evidence id %q", ev.ID)
			}
			if err := ev.Coordinate.Validate(asset.Modality); err != nil {
				return fmt.Errorf("evidence %q: %w", ev.ID, err)
			}
			evidenceOwners[ev.ID] = asset.Modality
		}
	}

	for _, asn := range c.Associations {
		if asn.ID == "" {
			return fmt.Errorf("association without id")
		}
		if asn.Confidence < 0 || asn.Confidence > 1 {
			return fmt.Errorf("association %q confidence out of [0,1]", asn.ID)
		}
		if len(asn.EvidenceIDs) < 2 {
			return fmt.Errorf("association %q must link at least two evidence items", asn.ID)
		}
		seen := make(map[string]struct{}, len(asn.EvidenceIDs))
		modalities := map[model.Modality]struct{}{}
		for _, evID := range asn.EvidenceIDs {
			modality, ok := evidenceOwners[evID]
			if !ok {
				return fmt.Errorf("association %q references unknown evidence %q", asn.ID, evID)
			}
			if _, dup := seen[evID]; dup {
				return fmt.Errorf("association %q lists evidence %q twice", asn.ID, evID)
			}
			seen[evID] = struct{}{}
			modalities[modality] = struct{}{}
		}
		if len(modalities) < 2 {
			return fmt.Errorf("association %q must span at least two modalities", asn.ID)
		}
	}
	return nil
}
