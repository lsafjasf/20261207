package mask

import "sort"

// Level is the authorization level attached to a caller.
// Higher levels may reveal more structural characters of a field,
// but raw sensitive values are never exposed through log/debug surfaces.
type Level int

const (
	LevelAnonymous Level = 0
	LevelSupport   Level = 1
	LevelAdmin     Level = 2
)

// String returns the stable, traceable name of an authorization level.
func (l Level) String() string {
	switch l {
	case LevelAnonymous:
		return "anonymous"
	case LevelSupport:
		return "support"
	case LevelAdmin:
		return "admin"
	default:
		return "unknown"
	}
}

// Caller identifies a registered caller and its authorization level.
type Caller struct {
	ID    string
	Level Level
}

// Directory maps caller tokens to their authorization level.
// Caller tokens are credentials, not memory content, and never enter log files.
type Directory struct {
	callers map[string]Caller
}

// NewDirectory builds a directory from caller records.
func NewDirectory(callers []Caller) *Directory {
	d := &Directory{callers: make(map[string]Caller, len(callers))}
	for _, c := range callers {
		d.callers[c.ID] = c
	}
	return d
}

// Resolve looks up a caller. An unknown/empty token resolves to an
// anonymous caller, which receives the strictest masking.
func (d *Directory) Resolve(token string) Caller {
	if c, ok := d.callers[token]; ok {
		return c
	}
	return Caller{ID: "anonymous", Level: LevelAnonymous}
}

// IDs returns the sorted caller IDs for configuration inspection.
func (d *Directory) IDs() []string {
	ids := make([]string, 0, len(d.callers))
	for id := range d.callers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
