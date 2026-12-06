package analyzer

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"schemamatrix/internal/model"
)

func lookupField(contract model.Contract, path string) (model.Field, bool) {
	for _, field := range contract.Fields {
		if field.Path == path {
			return field, true
		}
	}
	return model.Field{}, false
}

func getPath(root map[string]any, path string) (any, bool) {
	parts := strings.Split(path, ".")
	var current any = root
	for _, part := range parts {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func setPath(root map[string]any, path string, value any) {
	parts := strings.Split(path, ".")
	current := root
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = make(map[string]any)
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}

func deletePath(root map[string]any, path string) {
	parts := strings.Split(path, ".")
	current := root
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			return
		}
		current = next
	}
	delete(current, parts[len(parts)-1])
}

func enumValue(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case json.Number:
		return typed.String(), true
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(typed), true
	default:
		return "", false
	}
}

func enumContains(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

func transformTime(value any) (string, bool) {
	var millis int64
	switch typed := value.(type) {
	case json.Number:
		parsed, err := typed.Int64()
		if err != nil {
			return "", false
		}
		millis = parsed
	case float64:
		millis = int64(typed)
	case int64:
		millis = typed
	case int:
		millis = int64(typed)
	default:
		return "", false
	}
	return time.UnixMilli(millis).UTC().Format(time.RFC3339), true
}

func valueLabel(value any) string {
	if text, ok := enumValue(value); ok {
		return text
	}
	return fmt.Sprintf("%v", value)
}

func cloneMap(input map[string]any) map[string]any {
	output := make(map[string]any, len(input))
	for key, value := range input {
		if nested, ok := value.(map[string]any); ok {
			output[key] = cloneMap(nested)
			continue
		}
		output[key] = value
	}
	return output
}
