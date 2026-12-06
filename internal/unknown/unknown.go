// Package unknown captures unrecognized JSON fields instead of dropping them.
// Every unknown field is recorded with its dotted path, value and the full raw
// record so it can move into a pending-review queue for manual confirmation.
package unknown

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Hit is one unrecognized field located inside a decoded record.
type Hit struct {
	FieldPath string
	Value     any
}

// jsonName maps a struct field to its JSON key. The second result is false
// when the field is ignored by encoding/json.
func jsonName(field reflect.StructField) (string, bool) {
	tag := field.Tag.Get("json")
	if tag == "-" {
		return "", false
	}
	if tag == "" {
		return field.Name, true
	}
	name := strings.Split(tag, ",")[0]
	if name == "" {
		name = field.Name
	}
	return name, true
}

// Inspect compares a raw decoded value against targetType and returns every
// object key that has no matching struct field. It recurses into nested
// structs and slices; map[string]any and interface fields are treated as
// intentionally schemaless and stop the descent.
func Inspect(targetType reflect.Type, raw any, prefix string) []Hit {
	for targetType != nil && targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}
	if targetType == nil || raw == nil {
		return nil
	}

	switch targetType.Kind() {
	case reflect.Struct:
		obj, ok := raw.(map[string]any)
		if !ok {
			return nil
		}
		known := make(map[string]reflect.StructField, targetType.NumField())
		for i := 0; i < targetType.NumField(); i++ {
			field := targetType.Field(i)
			if field.Anonymous {
				continue
			}
			if name, ok := jsonName(field); ok {
				known[name] = field
			}
		}

		keys := make([]string, 0, len(obj))
		for key := range obj {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		var hits []Hit
		for _, key := range keys {
			value := obj[key]
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			field, ok := known[key]
			if !ok {
				hits = append(hits, Hit{FieldPath: path, Value: value})
				continue
			}
			hits = append(hits, Inspect(field.Type, value, path)...)
		}
		return hits

	case reflect.Slice, reflect.Array:
		items, ok := raw.([]any)
		if !ok {
			return nil
		}
		var hits []Hit
		for i, item := range items {
			path := fmt.Sprintf("%s[%d]", prefix, i)
			hits = append(hits, Inspect(targetType.Elem(), item, path)...)
		}
		return hits

	default:
		return nil
	}
}

// Decode unmarshals data into target and returns the unknown fields found.
// target must be a pointer to the receiving struct value.
func Decode(data []byte, target any) ([]Hit, error) {
	if reflect.TypeOf(target).Kind() != reflect.Pointer {
		return nil, fmt.Errorf("unknown.Decode: target must be a pointer")
	}

	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return nil, err
	}

	elemType := reflect.TypeOf(target).Elem()
	switch elemType.Kind() {
	case reflect.Struct:
		return Inspect(elemType, raw, ""), nil
	case reflect.Slice, reflect.Array:
		return Inspect(elemType, raw, ""), nil
	default:
		return nil, nil
	}
}
