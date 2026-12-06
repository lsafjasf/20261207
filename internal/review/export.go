package review

import (
	"errors"

	"datasetreview/internal/domain"
	"datasetreview/internal/mockbbox"
)

// TrainingEntry is one row of a training-ready export.
type TrainingEntry struct {
	SampleID          string   `json:"sampleId"`
	Category          string   `json:"category"`
	Source            string   `json:"source"`
	AnnotationVersion string   `json:"annotationVersion"`
	Label             string   `json:"label"`
	License           string   `json:"license"`
	ClusterID         string   `json:"clusterId,omitempty"`
	Sensitive         bool     `json:"sensitive"`
	SensitiveReasons  []string `json:"sensitiveReasons,omitempty"`
}

// TrainingSet returns every sample allowed in training. A disputed image that
// was moved into the quarantine set must never appear here; neither does any
// other quarantined record. Licenses stay attached per image, including
// inside duplicate clusters.
func (svc *Service) TrainingSet() []TrainingEntry {
	entries := []TrainingEntry{}
	for _, smp := range svc.store.Samples() {
		if smp.Status == domain.StatusQuarantined {
			continue
		}
		entries = append(entries, TrainingEntry{
			SampleID:          smp.ID,
			Category:          smp.Category,
			Source:            smp.Source,
			AnnotationVersion: smp.AnnotationVersion,
			Label:             smp.Label,
			License:           smp.License,
			ClusterID:         smp.ClusterID,
			Sensitive:         smp.Sensitive,
			SensitiveReasons:  smp.SensitiveReasons,
		})
	}
	return entries
}

// QuarantineList returns the full quarantine set with arbitrator evidence.
type QuarantineEntry struct {
	SampleID   string        `json:"sampleId"`
	Category   string        `json:"category"`
	Reason     string        `json:"reason"`
	Arbitrator string        `json:"arbitrator"`
	At         string        `json:"at"`
	Sample     domain.Sample `json:"sample"`
}

// Quarantine returns every quarantined image and the arbitration that put it
// there, proving the arbitrator identity is retained.
func (svc *Service) Quarantine() []QuarantineEntry {
	out := []QuarantineEntry{}
	for _, smp := range svc.store.Samples() {
		if smp.Status != domain.StatusQuarantined {
			continue
		}
		entry := QuarantineEntry{
			SampleID: smp.ID,
			Category: smp.Category,
			Sample:   smp,
		}
		if len(smp.Arbitrations) > 0 {
			last := smp.Arbitrations[len(smp.Arbitrations)-1]
			entry.Reason = last.Reason
			entry.Arbitrator = last.Arbitrator
			entry.At = last.At.String()
		}
		out = append(out, entry)
	}
	return out
}

// MockBBoxes exposes local mocked boxes for a sample, never a live model.
func (svc *Service) MockBBoxes(sampleID string) ([]domain.BBox, error) {
	if _, err := svc.Get(sampleID); err != nil {
		return nil, err
	}
	boxes, err := svc.bbox.ForSample(sampleID)
	if errors.Is(err, mockbbox.ErrNoMockBox) {
		return []domain.BBox{}, nil
	}
	return boxes, err
}
