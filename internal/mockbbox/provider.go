// Package mockbbox serves bounding boxes from a local mock file. It exists so
// downstream code can consume box-shaped data without calling any live model.
package mockbbox

import (
	"errors"

	"datasetreview/internal/domain"
	"datasetreview/internal/store"
)

// Provider reads mocked boxes through the JSON-backed store.
type Provider struct {
	store *store.Store
}

// New builds a Provider over the given store.
func New(st *store.Store) *Provider {
	return &Provider{store: st}
}

// ErrNoMockBox is returned when the local mock has no box for a sample.
var ErrNoMockBox = errors.New("no mocked bounding box for sample")

// ForSample returns the locally mocked boxes for one sample.
func (p *Provider) ForSample(sampleID string) ([]domain.BBox, error) {
	boxes := p.store.BBoxesFor(sampleID)
	if len(boxes) == 0 {
		return nil, ErrNoMockBox
	}
	for _, box := range boxes {
		if box.Width <= 0 || box.Height <= 0 {
			return nil, errors.New("mocked bounding box has non-positive dimensions")
		}
	}
	return boxes, nil
}

// All returns every mocked box with its source marked as local.
func (p *Provider) All() []domain.BBox {
	return p.store.BBoxes()
}
