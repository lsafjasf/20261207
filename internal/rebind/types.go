// Package rebind ties image hashing, coordinate transforms, region versions
// and the local mock model together. Unmappable regions are invalidated and
// their old references retained; the model only fills unlocked parts.
package rebind

import (
	"image"
	"time"

	"imagerebind/internal/imaging"
	"imagerebind/internal/mockmodel"
	"imagerebind/internal/registry"
)

// RegionDiff is the traceable per-region outcome of one rebinding.
type RegionDiff struct {
	RegionID       string                `json:"regionId"`
	Label          string                `json:"label"`
	Locked         bool                  `json:"locked"`
	StatusBefore   registry.RegionStatus `json:"statusBefore"`
	StatusAfter    registry.RegionStatus `json:"statusAfter"`
	RectBefore     registry.Rect         `json:"rectBefore"`
	RectAfter      registry.Rect         `json:"rectAfter"`
	Mapped         bool                  `json:"mapped"`
	Reason         string                `json:"reason"`
	ModelSuggested bool                  `json:"modelSuggested"`
	Suggestion     *Suggestion           `json:"suggestion,omitempty"`
	Snapshots      []registry.Snapshot   `json:"snapshots"`
}

// Suggestion is a mock model candidate attached to a region for review.
type Suggestion struct {
	Label      string        `json:"label"`
	Rect       registry.Rect `json:"rect"`
	Confidence float64       `json:"confidence"`
}

// ImageDiff compares the original version with the current version.
type ImageDiff struct {
	ImageID            string            `json:"imageId"`
	FromVersion        int               `json:"fromVersion"`
	ToVersion          int               `json:"toVersion"`
	ContentHashBefore  string            `json:"contentHashBefore"`
	ContentHashAfter   string            `json:"contentHashAfter"`
	PerceptualDistance int               `json:"perceptualDistance"`
	Similarity         float64           `json:"similarity"`
	WidthBefore        int               `json:"widthBefore"`
	WidthAfter         int               `json:"widthAfter"`
	HeightBefore       int               `json:"heightBefore"`
	HeightAfter        int               `json:"heightAfter"`
	Transform          imaging.Transform `json:"transform"`
}

// Report is the full traceable execution result, also delivered as a JSON file.
type Report struct {
	ID            string       `json:"id"`
	ImageID       string       `json:"imageId"`
	GeneratedAt   time.Time    `json:"generatedAt"`
	Image         ImageDiff    `json:"image"`
	Regions       []RegionDiff `json:"regions"`
	ModelFailures int          `json:"modelFailures"`
	OutboxPath    string       `json:"outboxPath,omitempty"`
}

// Model is the recognition seam used by the engine. *mockmodel.Model
// implements it; tests can substitute a fake.
type Model interface {
	Recognize(req mockmodel.Request, img image.Image) ([]mockmodel.Candidate, error)
}
