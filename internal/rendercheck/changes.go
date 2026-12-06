package rendercheck

import (
	"encoding/json"
	"fmt"
	"strings"
)

type ConfigChangeOutcome struct {
	Recalculation Recalculation `json:"recalculation"`
	Expected      RenderConfig  `json:"expected"`
	Results       []Result      `json:"results"`
}

func (e *Engine) ChangeConfig(request ConfigChangeRequest) (ConfigChangeOutcome, error) {
	caller, err := cleanCaller(request.Caller)
	if err != nil {
		return ConfigChangeOutcome{}, err
	}
	field := NormalizeChangeField(request.Field)
	if field == "" || len(request.Value) == 0 {
		return ConfigChangeOutcome{}, fmt.Errorf("%w: field and value are required", ErrInvalid)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	next := cloneState(e.state)
	if err := applyConfigChange(&next.Expected, request.Field, request.Value); err != nil {
		return ConfigChangeOutcome{}, err
	}
	if err := validateRenderConfig(next.Expected); err != nil {
		return ConfigChangeOutcome{}, err
	}

	affected := make([]string, 0)
	for index := range next.Components {
		component := &next.Components[index]
		if !ComponentAffected(*component, field) {
			continue
		}
		component.Revision++
		affected = append(affected, component.ID)
	}
	recalculated := []string{}
	preserved := []string{}
	for index := range next.Results {
		result := &next.Results[index]
		if !containsID(affected, result.ComponentID) {
			continue
		}
		if result.Confirmed != nil {
			preserved = append(preserved, result.ID)
			continue
		}
		component := next.Components[e.componentIndex(&next, result.ComponentID)]
		result.Expected = next.Expected
		result.Revision = component.Revision
		result.UpdatedAt = e.now().UTC()
		result.Differences = CompareConfigs(result.Expected, result.Actual)
		if len(result.Differences) == 0 {
			result.Status = ResultMatch
		} else {
			result.Status = ResultAnomaly
			snapshotID, err := e.persistSnapshotLocked(&next, result)
			if err != nil {
				return ConfigChangeOutcome{}, err
			}
			result.SnapshotIDs = appendUnique(result.SnapshotIDs, snapshotID)
		}
		recalculated = append(recalculated, result.ID)
	}

	record := Recalculation{
		ID:              fmt.Sprintf("recalc-%06d", len(next.Recalculations)+1),
		Field:           field,
		Caller:          caller,
		Affected:        affected,
		Recalculated:    recalculated,
		PreservedManual: preserved,
		CreatedAt:       e.now().UTC(),
	}
	next.Recalculations = append(next.Recalculations, record)
	if err := e.saveStateLocked(next); err != nil {
		return ConfigChangeOutcome{}, err
	}
	return ConfigChangeOutcome{
		Recalculation: record,
		Expected:      e.state.Expected,
		Results:       resultsByIDs(&e.state, recalculated),
	}, nil
}

func (e *Engine) ConfirmResult(id string, request ConfirmRequest) (Result, error) {
	caller, err := cleanCaller(request.Caller)
	if err != nil {
		return Result{}, err
	}
	decision := strings.TrimSpace(request.Decision)
	if decision == "" {
		decision = "confirmed"
	}
	switch decision {
	case "confirmed", "accepted", "dismissed", "rejected":
	default:
		return Result{}, fmt.Errorf("%w: unsupported decision %q", ErrInvalid, decision)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	next := cloneState(e.state)
	index := -1
	for candidate := range next.Results {
		if next.Results[candidate].ID == id {
			index = candidate
			break
		}
	}
	if index < 0 {
		return Result{}, fmt.Errorf("%w: result %q", ErrNotFound, id)
	}
	if next.Results[index].Confirmed != nil {
		return Result{}, fmt.Errorf("%w: result %q is already confirmed", ErrConflict, id)
	}
	next.Results[index].Confirmed = &Confirmation{
		Caller:   caller,
		Decision: decision,
		Note:     strings.TrimSpace(request.Note),
		At:       e.now().UTC(),
	}
	next.Results[index].UpdatedAt = e.now().UTC()
	if err := e.saveStateLocked(next); err != nil {
		return Result{}, err
	}
	return e.state.Results[index], nil
}

func applyConfigChange(config *RenderConfig, rawField string, raw json.RawMessage) error {
	field := strings.TrimSpace(rawField)
	lower := strings.ToLower(field)
	switch {
	case lower == "viewport":
		var value Viewport
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("%w: invalid viewport value", ErrInvalid)
		}
		config.Viewport = value
		return nil
	case lower == "font":
		var value Font
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("%w: invalid font value", ErrInvalid)
		}
		config.Font = value
		return nil
	case lower == "features":
		var value Features
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("%w: invalid features value", ErrInvalid)
		}
		if config.Features == nil {
			config.Features = Features{}
		}
		for key, enabled := range value {
			config.Features[key] = enabled
		}
		return nil
	case strings.HasPrefix(lower, "viewport."):
		return applyViewportField(&config.Viewport, lower, raw)
	case strings.HasPrefix(lower, "font."):
		return applyFontField(&config.Font, lower, raw)
	case strings.HasPrefix(lower, "feature.") || strings.HasPrefix(lower, "features."):
		key := featureKey(field)
		if key == "" {
			return fmt.Errorf("%w: feature name is required", ErrInvalid)
		}
		var enabled bool
		if err := json.Unmarshal(raw, &enabled); err != nil {
			return fmt.Errorf("%w: feature value must be a boolean", ErrInvalid)
		}
		if config.Features == nil {
			config.Features = Features{}
		}
		config.Features[key] = enabled
		return nil
	default:
		return fmt.Errorf("%w: unsupported config field %q", ErrInvalid, field)
	}
}

func featureKey(field string) string {
	lower := strings.ToLower(field)
	if strings.HasPrefix(lower, "feature.") {
		return field[len("feature."):]
	}
	if strings.HasPrefix(lower, "features.") {
		return field[len("features."):]
	}
	return ""
}
