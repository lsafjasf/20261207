package rendercheck

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func cloneFeatures(in Features) Features {
	out := make(Features, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func MergeConfig(base RenderConfig, patch *ConfigPatch) RenderConfig {
	merged := RenderConfig{
		Viewport: base.Viewport,
		Font:     base.Font,
		Features: cloneFeatures(base.Features),
	}
	if merged.Features == nil {
		merged.Features = Features{}
	}
	if patch == nil {
		return merged
	}
	if patch.Viewport != nil {
		merged.Viewport = *patch.Viewport
	}
	if patch.Font != nil {
		merged.Font = *patch.Font
	}
	for key, value := range patch.Features {
		merged.Features[key] = value
	}
	return merged
}

func CompareConfigs(expected, actual RenderConfig) []Difference {
	diffs := make([]Difference, 0, 12)
	add := func(field string, want, got any) {
		diffs = append(diffs, Difference{Field: field, Expected: want, Actual: got})
	}

	if expected.Viewport.Width != actual.Viewport.Width {
		add("viewport.width", expected.Viewport.Width, actual.Viewport.Width)
	}
	if expected.Viewport.Height != actual.Viewport.Height {
		add("viewport.height", expected.Viewport.Height, actual.Viewport.Height)
	}
	if expected.Viewport.DevicePixelRatio != actual.Viewport.DevicePixelRatio {
		add("viewport.devicePixelRatio", expected.Viewport.DevicePixelRatio, actual.Viewport.DevicePixelRatio)
	}
	if expected.Font.Family != actual.Font.Family {
		add("font.family", expected.Font.Family, actual.Font.Family)
	}
	if expected.Font.Size != actual.Font.Size {
		add("font.size", expected.Font.Size, actual.Font.Size)
	}
	if expected.Font.Weight != actual.Font.Weight {
		add("font.weight", expected.Font.Weight, actual.Font.Weight)
	}
	if expected.Font.LineHeight != actual.Font.LineHeight {
		add("font.lineHeight", expected.Font.LineHeight, actual.Font.LineHeight)
	}

	keys := make(map[string]struct{}, len(expected.Features)+len(actual.Features))
	for key := range expected.Features {
		keys[key] = struct{}{}
	}
	for key := range actual.Features {
		keys[key] = struct{}{}
	}
	sorted := make([]string, 0, len(keys))
	for key := range keys {
		sorted = append(sorted, key)
	}
	sort.Strings(sorted)
	for _, key := range sorted {
		// A missing toggle has the same effective value as an explicit false.
		want := expected.Features[key]
		got := actual.Features[key]
		if want != got {
			add("features."+key, want, got)
		}
	}
	return diffs
}

func NormalizeChangeField(field string) string {
	field = strings.TrimSpace(field)
	switch {
	case field == "viewer" || strings.HasPrefix(field, "viewport."):
		return "viewport"
	case strings.HasPrefix(field, "font."):
		return "font"
	case strings.HasPrefix(field, "features."):
		return field
	case strings.HasPrefix(field, "feature."):
		return "features." + strings.TrimPrefix(field, "feature.")
	default:
		return field
	}
}

func ComponentAffected(component Component, normalizedField string) bool {
	for _, dependency := range component.DependsOn {
		dependency = NormalizeChangeField(dependency)
		if dependency == normalizedField {
			return true
		}
		if normalizedField != "" && strings.HasPrefix(normalizedField, "features.") && dependency == "features" {
			return true
		}
	}
	return false
}

func ConfigHash(componentID string, config RenderConfig) string {
	payload, _ := json.Marshal(struct {
		Component string       `json:"component"`
		Config    RenderConfig `json:"config"`
	}{Component: componentID, Config: config})
	sum := sha256.Sum256(payload)
	return fmt.Sprintf("%x", sum[:])
}
