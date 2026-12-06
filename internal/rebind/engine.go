package rebind

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"imagerebind/internal/imagestore"
	"imagerebind/internal/imaging"
	"imagerebind/internal/registry"
)

// Engine orchestrates version registration, region rebinding and outbox
// delivery.
type Engine struct {
	Store   *registry.Store
	Images  *imagestore.Store
	Model   Model
	Outbox  string
	nowFunc func() time.Time
}

// New wires an engine and ensures the outbox directory exists.
func New(store *registry.Store, images *imagestore.Store, model Model, outbox string) (*Engine, error) {
	if err := os.MkdirAll(outbox, 0o755); err != nil {
		return nil, err
	}
	return &Engine{
		Store:   store,
		Images:  images,
		Model:   model,
		Outbox:  outbox,
		nowFunc: func() time.Time { return time.Now().UTC() },
	}, nil
}

// RegisterImage stores the first version of a logical image.
func (e *Engine) RegisterImage(id string, decoded *imaging.DecodedImage) (*registry.Version, error) {
	ph := imaging.PerceptualHash(decoded.Image)
	v := registry.Version{
		ContentHash: imaging.ContentHash(decoded.Raw),
		Perceptual:  ph,
		Width:       imaging.Width(decoded.Image),
		Height:      imaging.Height(decoded.Image),
		Format:      decoded.Format,
	}
	img, err := e.Store.CreateImage(id, v)
	if err != nil {
		return nil, err
	}
	created := img.Versions[1]
	if _, err := e.Images.Save(id, created.Number, decoded.Format, decoded.Raw); err != nil {
		return nil, err
	}
	return created, e.Store.Persist()
}

// AddVersion stores another encoding of an existing image and rebinds every
// region. The returned report is also written to the JSON outbox.
func (e *Engine) AddVersion(id string, decoded *imaging.DecodedImage) (*Report, error) {
	img, err := e.Store.GetImage(id)
	if err != nil {
		return nil, err
	}
	fromNumber := img.NextVer - 1
	from := img.Versions[fromNumber]
	// Geometric detection always uses the registered original as the anchor so
	// chained variants cannot accumulate drift; hash-level diffs still compare
	// against the immediately previous version.
	origin, err := e.Images.Load(id, 1)
	if err != nil {
		return nil, err
	}

	transform := imaging.Detect(origin.Image, decoded.Image)
	v := registry.Version{
		ContentHash: imaging.ContentHash(decoded.Raw),
		Perceptual:  imaging.PerceptualHash(decoded.Image),
		Width:       imaging.Width(decoded.Image),
		Height:      imaging.Height(decoded.Image),
		Format:      decoded.Format,
		DerivedFrom: fromNumber,
	}
	saved, err := e.Store.AddVersion(id, v)
	if err != nil {
		return nil, err
	}
	if _, err := e.Images.Save(id, saved.Number, decoded.Format, decoded.Raw); err != nil {
		return nil, err
	}

	report := &Report{
		ID:          fmt.Sprintf("rebind-%s-v%d", id, saved.Number),
		ImageID:     id,
		GeneratedAt: e.nowFunc(),
		Image:       e.buildImageDiff(id, from, saved, transform),
	}

	for _, region := range sortedRegions(img.Regions) {
		diff := e.rebindRegion(id, saved.Number, region, transform, decoded)
		report.Regions = append(report.Regions, diff)
		if diff.ModelSuggested && diff.Suggestion == nil {
			report.ModelFailures++
		}
	}

	if err := e.Store.Persist(); err != nil {
		return nil, err
	}
	path, err := e.deliver(report)
	if err != nil {
		return nil, err
	}
	report.OutboxPath = path
	return report, nil
}

func (e *Engine) buildImageDiff(id string, from, to *registry.Version, t imaging.Transform) ImageDiff {
	return ImageDiff{
		ImageID:            id,
		FromVersion:        from.Number,
		ToVersion:          to.Number,
		ContentHashBefore:  from.ContentHash,
		ContentHashAfter:   to.ContentHash,
		PerceptualDistance: imaging.HammingDistance(from.Perceptual, to.Perceptual),
		Similarity:         imaging.SimilarityScore(from.Perceptual, to.Perceptual),
		WidthBefore:        from.Width,
		WidthAfter:         to.Width,
		HeightBefore:       from.Height,
		HeightAfter:        to.Height,
		Transform:          t,
	}
}

func (e *Engine) deliver(report *Report) (string, error) {
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(e.Outbox, report.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}
