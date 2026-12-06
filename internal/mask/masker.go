package mask

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// Kind classifies a field so the masker can apply field-specific rules.
type Kind string

const (
	KindUnknown Kind = "unknown"
	KindEmail   Kind = "email"
	KindPhone   Kind = "phone"
	KindName    Kind = "name"
	KindIDCard  Kind = "idcard"
	KindAddress Kind = "address"
	KindText    Kind = "text"
)

// ErrMaskingFailed is returned when a value cannot be masked safely.
// The error never carries the offending raw value.
var ErrMaskingFailed = errors.New("masking failed")

// Failure describes why a field could not be masked without exposing it.
type Failure struct {
	Field  string `json:"field"`
	Kind   Kind   `json:"kind"`
	Reason string `json:"reason"`
}

func (f Failure) Error() string { return f.Reason }

// Field is a single named value stored on a memory.
type Field struct {
	Name  string `json:"name"`
	Kind  Kind   `json:"kind"`
	Value string `json:"value"`
}

// MaskedField is the traceable, redacted view of a field.
type MaskedField struct {
	Field     string `json:"field"`
	Kind      Kind   `json:"kind"`
	Level     Level  `json:"level"`
	Masked    string `json:"masked"`
	Revealed  bool   `json:"revealed"`
	Character int    `json:"character_count"`
}

// Masker applies field- and caller-level masking rules.
type Masker struct{}

// New returns the standard masker.
func New() *Masker { return &Masker{} }

// InferKind derives a field kind from its name when the caller does not
// declare one explicitly.
func InferKind(name string) Kind {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "email") || strings.Contains(n, "mail"):
		return KindEmail
	case strings.Contains(n, "phone") || strings.Contains(n, "mobile") || strings.Contains(n, "tel"):
		return KindPhone
	case strings.Contains(n, "name"):
		return KindName
	case strings.Contains(n, "idcard") || strings.Contains(n, "identity") || strings.Contains(n, "id_no"):
		return KindIDCard
	case strings.Contains(n, "address") || strings.Contains(n, "addr") || strings.Contains(n, "city"):
		return KindAddress
	default:
		return KindUnknown
	}
}

// Mask redacts one field for the given caller level.
func (m *Masker) Mask(f Field, level Level) (MaskedField, error) {
	view := MaskedField{Field: f.Name, Kind: f.Kind, Level: level, Character: utf8.RuneCountInString(f.Value)}
	if strings.TrimSpace(f.Value) == "" {
		return view, Failure{Field: f.Name, Kind: f.Kind, Reason: "empty value cannot be validated for masking"}
	}

	var masked string
	revealed := false
	switch f.Kind {
	case KindEmail:
		local, domain, ok := strings.Cut(f.Value, "@")
		if !ok || local == "" || !strings.Contains(domain, ".") {
			return view, Failure{Field: f.Name, Kind: f.Kind, Reason: "value is not a valid email address"}
		}
		revealed = level != LevelAnonymous
		masked = maskEmail(local, domain, level)
	case KindPhone:
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, f.Value)
		if len(digits) < 7 {
			return view, Failure{Field: f.Name, Kind: f.Kind, Reason: "value is not a valid phone number"}
		}
		revealed = level != LevelAnonymous
		masked = maskPhone(digits, level)
	case KindName:
		masked = maskRunes(f.Value, level, 0)
	case KindIDCard:
		if utf8.RuneCountInString(f.Value) < 8 {
			return view, Failure{Field: f.Name, Kind: f.Kind, Reason: "value is not a valid identity number"}
		}
		revealed = level == LevelAdmin
		masked = maskRunes(f.Value, level, 4)
	case KindAddress:
		masked = maskRunes(f.Value, level, 0)
	case KindText, KindUnknown:
		masked = strings.Repeat("*", min(view.Character, 16))
	default:
		return view, Failure{Field: f.Name, Kind: f.Kind, Reason: "unsupported field kind"}
	}

	view.Masked = masked
	view.Revealed = revealed
	return view, nil
}

// MaskFields redacts a set of fields and returns both the redacted views and
// the failures encountered. A failure means the raw value is withheld.
func (m *Masker) MaskFields(fields []Field, level Level) ([]MaskedField, []Failure) {
	views := make([]MaskedField, 0, len(fields))
	var failures []Failure
	for _, f := range fields {
		view, err := m.Mask(f, level)
		if err != nil {
			var fail Failure
			if errors.As(err, &fail) {
				failures = append(failures, fail)
			}
			continue
		}
		views = append(views, view)
	}
	return views, failures
}

func maskEmail(local, domain string, level Level) string {
	switch level {
	case LevelAdmin:
		if len(local) > 2 {
			return local[:2] + strings.Repeat("*", len(local)-2) + "@" + domain
		}
		return strings.Repeat("*", len(local)) + "@" + domain
	case LevelSupport:
		return local[:1] + strings.Repeat("*", max(len(local)-1, 1)) + "@" + domain
	default:
		return strings.Repeat("*", len(local)) + "@" + domain
	}
}

func maskPhone(digits string, level Level) string {
	switch level {
	case LevelAdmin:
		return strings.Repeat("*", len(digits)-4) + digits[len(digits)-4:]
	case LevelSupport:
		return strings.Repeat("*", len(digits)-2) + digits[len(digits)-2:]
	default:
		return strings.Repeat("*", len(digits))
	}
}

// maskRunes keeps up to keep tail runes for admin callers; everyone else
// receives fully collapsed output.
func maskRunes(value string, level Level, keep int) string {
	runes := []rune(value)
	if level == LevelAdmin && keep > 0 && len(runes) > keep {
		return strings.Repeat("*", len(runes)-keep) + string(runes[len(runes)-keep:])
	}
	return strings.Repeat("*", len(runes))
}
