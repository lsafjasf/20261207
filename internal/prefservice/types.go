package prefservice

import "time"

// Kind identifies which preference dimension a record describes.
type Kind string

const (
	KindLanguage   Kind = "language"
	KindTimezone   Kind = "timezone"
	KindSalutation Kind = "salutation"
)

// Source describes where a preference value originated.
type Source string

const (
	// SourceExplicit is an explicit, user-confirmed setting.
	SourceExplicit Source = "explicit"
	// SourceRecent is inferred from recent usage.
	SourceRecent Source = "recent"
	// SourceSession is a temporary, single-session selection.
	SourceSession Source = "session"
)

// Scope expresses how broadly a preference applies. Narrower scopes
// outrank broader scopes within the same source.
type Scope string

const (
	ScopeUser   Scope = "user"
	ScopeApp    Scope = "app"
	ScopeGroup  Scope = "group"
	ScopeGlobal Scope = "global"
)

// scopeRank gives smaller numbers a higher applicability.
var scopeRank = map[Scope]int{
	ScopeUser:   0,
	ScopeApp:    1,
	ScopeGroup:  2,
	ScopeGlobal: 3,
}

// Preference is one stored preference record.
type Preference struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Kind      Kind      `json:"kind"`
	Value     string    `json:"value"`
	Source    Source    `json:"source"`
	Scope     Scope     `json:"scope"`
	UpdatedAt time.Time `json:"updatedAt"`
	Run       int64     `json:"run"`
	Version   int64     `json:"version"`
	SessionID string    `json:"sessionId,omitempty"`
}

// Resolution is the outcome of ranking the candidates of one kind.
type Resolution struct {
	Kind       Kind          `json:"kind"`
	Selected   *Preference   `json:"selected,omitempty"`
	Candidates []*Preference `json:"candidates"`
}

// Conflict records two records that disagreed for the same user and kind.
type Conflict struct {
	ID        string      `json:"id"`
	UserID    string      `json:"userid"`
	Kind      Kind        `json:"kind"`
	Winner    *Preference `json:"winner"`
	Loser     *Preference `json:"loser"`
	Reason    string      `json:"reason"`
	Run       int64       `json:"run"`
	Version   int64       `json:"version"`
	CreatedAt time.Time   `json:"createdAt"`
}

// ArchivedPreference keeps a superseded record together with the diff
// of its value against the record that replaced it.
type ArchivedPreference struct {
	Record     *Preference `json:"record"`
	OldValue   string      `json:"oldValue"`
	NewValue   string      `json:"newValue"`
	Reason     string      `json:"reason"`
	Run        int64       `json:"run"`
	Version    int64       `json:"version"`
	ArchivedAt time.Time   `json:"archivedAt"`
}
