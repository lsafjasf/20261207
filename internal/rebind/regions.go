package rebind

import (
	"fmt"
	"sort"

	"imagerebind/internal/imaging"
	"imagerebind/internal/mockmodel"
	"imagerebind/internal/registry"
)

func sortedRegions(regions map[string]*registry.Region) []*registry.Region {
	ids := make([]string, 0, len(regions))
	for id := range regions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]*registry.Region, 0, len(ids))
	for _, id := range ids {
		out = append(out, regions[id])
	}
	return out
}

func (e *Engine) rebindRegion(imageID string, version int, region *registry.Region, t imaging.Transform, decoded *imaging.DecodedImage) RegionDiff {
	diff := RegionDiff{
		RegionID:     region.ID,
		Label:        region.Label,
		Locked:       region.Locked,
		StatusBefore: region.Status,
		RectBefore:   region.Rect,
	}

	// An already invalid region must not silently become active again just
	// because a later variant happens to be mappable.
	if region.Status == registry.StatusInvalid {
		reason := "kept invalid pending manual confirmation; old reference retained"
		updated, err := e.Store.ApplyRegionState(imageID, region.ID, version, region.Rect, registry.StatusInvalid, reason)
		if err == nil {
			diff.StatusAfter = updated.Status
			diff.RectAfter = updated.Rect
			diff.Snapshots = updated.History
		}
		diff.Reason = reason
		return diff
	}

	mappedRect, ok := imaging.MapRect(t, imaging.Rect(region.Rect))
	diff.Mapped = ok

	switch {
	case ok:
		reason := fmt.Sprintf("mapped via %s transform from version %d", t.Kind, region.Version)
		updated, err := e.Store.ApplyRegionState(imageID, region.ID, version, registry.Rect(mappedRect), registry.StatusActive, reason)
		if err == nil {
			diff.StatusAfter = updated.Status
			diff.RectAfter = updated.Rect
			diff.Snapshots = updated.History
		}
		diff.Reason = reason
	default:
		reason := fmt.Sprintf("unmappable under %s transform; invalidated, old reference retained", t.Kind)
		updated, err := e.Store.ApplyRegionState(imageID, region.ID, version, region.Rect, registry.StatusInvalid, reason)
		if err == nil {
			diff.StatusAfter = updated.Status
			diff.RectAfter = updated.Rect
			diff.Snapshots = updated.History
		}
		diff.Reason = reason
		if !region.Locked {
			e.fillSuggestion(imageID, version, region.ID, decoded, &diff)
		} else {
			diff.Reason += "; locked region skipped by model re-identification"
		}
	}
	return diff
}

func (e *Engine) fillSuggestion(imageID string, version int, regionID string, decoded *imaging.DecodedImage, diff *RegionDiff) {
	candidates, err := e.Model.Recognize(mockmodel.Request{
		ImageID:       imageID,
		Version:       version,
		Width:         imaging.Width(decoded.Image),
		Height:        imaging.Height(decoded.Image),
		MaxCandidates: 1,
	}, decoded.Image)
	diff.ModelSuggested = true
	if err != nil {
		diff.Reason += "; model re-identification failed (see failures.jsonl)"
		return
	}
	if len(candidates) == 0 {
		diff.Reason += "; model returned no candidate"
		return
	}
	c := candidates[0]
	diff.Suggestion = &Suggestion{
		Label:      c.Label,
		Rect:       registry.Rect{X: c.X, Y: c.Y, Width: c.Width, Height: c.Height},
		Confidence: c.Confidence,
	}
	diff.Reason += fmt.Sprintf("; model suggested replacement for region %s", regionID)
}

// Confirm applies a human decision to an invalidated region.
func (e *Engine) Confirm(imageID, regionID string, accept bool, r registry.Rect, reason string) (*registry.Region, error) {
	region, err := e.Store.ConfirmRegion(imageID, regionID, accept, r, humanReason(reason))
	if err != nil {
		return nil, err
	}
	return region, e.Store.Persist()
}

func humanReason(reason string) string {
	if reason == "" {
		return "manual confirmation"
	}
	return "manual confirmation: " + reason
}
