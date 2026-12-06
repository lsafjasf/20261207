package rendercheck

import (
	"encoding/json"
	"fmt"
	"strings"
)

func applyViewportField(viewport *Viewport, field string, raw json.RawMessage) error {
	switch field {
	case "viewport.width":
		return decodeInto(raw, &viewport.Width, "viewport width")
	case "viewport.height":
		return decodeInto(raw, &viewport.Height, "viewport height")
	case "viewport.devicepixelratio", "viewport.device_pixel_ratio", "viewport.dpr":
		return decodeInto(raw, &viewport.DevicePixelRatio, "device pixel ratio")
	default:
		return fmt.Errorf("%w: unsupported viewport field %q", ErrInvalid, field)
	}
}

func applyFontField(font *Font, field string, raw json.RawMessage) error {
	switch field {
	case "font.family":
		return decodeInto(raw, &font.Family, "font family")
	case "font.size":
		return decodeInto(raw, &font.Size, "font size")
	case "font.weight":
		return decodeInto(raw, &font.Weight, "font weight")
	case "font.lineheight", "font.line_height":
		return decodeInto(raw, &font.LineHeight, "font line height")
	default:
		return fmt.Errorf("%w: unsupported font field %q", ErrInvalid, field)
	}
}

func decodeInto(raw json.RawMessage, target any, label string) error {
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("%w: invalid %s value", ErrInvalid, label)
	}
	return nil
}

func validateRenderConfig(config RenderConfig) error {
	if config.Viewport.Width <= 0 || config.Viewport.Height <= 0 {
		return fmt.Errorf("%w: viewport dimensions must be positive", ErrInvalid)
	}
	if config.Viewport.DevicePixelRatio < 0 {
		return fmt.Errorf("%w: device pixel ratio cannot be negative", ErrInvalid)
	}
	if strings.TrimSpace(config.Font.Family) == "" {
		return fmt.Errorf("%w: font family is required", ErrInvalid)
	}
	if config.Font.Size <= 0 {
		return fmt.Errorf("%w: font size must be positive", ErrInvalid)
	}
	if config.Font.Weight < 0 || config.Font.Weight > 1000 {
		return fmt.Errorf("%w: font weight must be between 0 and 1000", ErrInvalid)
	}
	return nil
}

func containsID(values []string, id string) bool {
	for _, value := range values {
		if value == id {
			return true
		}
	}
	return false
}

func resultsByIDs(state *State, ids []string) []Result {
	out := make([]Result, 0, len(ids))
	for _, id := range ids {
		for _, result := range state.Results {
			if result.ID == id {
				out = append(out, result)
				break
			}
		}
	}
	return out
}
