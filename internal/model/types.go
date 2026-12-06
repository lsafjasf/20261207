// Package model defines the unified cross-modal domain types: the shared
// temporal, spatial and document coordinate systems, evidence and receipts.
package model

import (
	"errors"
	"strings"
)

// Modality identifies the source medium of an evidence item.
type Modality string

const (
	ModalityImage    Modality = "image"
	ModalityAudio    Modality = "audio"
	ModalityDocument Modality = "document"
)

// OrderedModalities guarantees search output keeps a stable per-modality order
// instead of interleaving hits from different modalities.
var OrderedModalities = []Modality{ModalityImage, ModalityAudio, ModalityDocument}

// Valid reports whether m is one of the supported modalities.
func (m Modality) Valid() bool {
	for _, known := range OrderedModalities {
		if m == known {
			return true
		}
	}
	return false
}

// CoordinateKind is the coordinate system used by an evidence item.
type CoordinateKind string

const (
	CoordTemporal CoordinateKind = "temporal"
	CoordSpatial  CoordinateKind = "spatial"
	CoordDocument CoordinateKind = "document"
)

// Coordinate is the unified coordinate value. Only the fields relevant to Kind
// are populated; the raw values are retained exactly as provided by the mock so
// each modality keeps its original coordinates.
type Coordinate struct {
	Kind CoordinateKind `json:"kind"`

	// Temporal coordinates (audio), milliseconds.
	StartMS int64 `json:"start_ms,omitempty"`
	EndMS   int64 `json:"end_ms,omitempty"`

	// Spatial coordinates (image). X/Y are the box origin; values are raw
	// pixels or normalized fractions depending on Unit.
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
	Unit   string  `json:"unit,omitempty"`

	// Document coordinates: page plus character offset range.
	Page        int `json:"page,omitempty"`
	StartOffset int `json:"start_offset,omitempty"`
	EndOffset   int `json:"end_offset,omitempty"`
}

// Validate enforces the single coordinate system each modality is allowed to
// use and the ordering constraints inside that system.
func (c Coordinate) Validate(modality Modality) error {
	switch modality {
	case ModalityAudio:
		if c.Kind != CoordTemporal {
			return errors.New("audio evidence must use a temporal coordinate")
		}
		if c.StartMS < 0 || c.EndMS < c.StartMS {
			return errors.New("temporal coordinate requires 0 <= start_ms <= end_ms")
		}
	case ModalityImage:
		if c.Kind != CoordSpatial {
			return errors.New("image evidence must use a spatial coordinate")
		}
		if c.Width < 0 || c.Height < 0 {
			return errors.New("spatial coordinate requires non-negative width/height")
		}
	case ModalityDocument:
		if c.Kind != CoordDocument {
			return errors.New("document evidence must use a document coordinate")
		}
		if c.Page < 1 || c.StartOffset < 0 || c.EndOffset < c.StartOffset {
			return errors.New("document coordinate requires page >= 1 and 0 <= start_offset <= end_offset")
		}
	default:
		return errors.New("unknown modality: " + string(modality))
	}
	return nil
}

// Evidence is a single content-level hit anchor within an asset.
type Evidence struct {
	ID         string     `json:"id"`
	Term       string     `json:"term"`
	Coordinate Coordinate `json:"coordinate"`
}

// NormalizedTerm is the comparison form used for real content correspondence.
func NormalizedTerm(term string) string {
	return strings.ToLower(strings.TrimSpace(term))
}
