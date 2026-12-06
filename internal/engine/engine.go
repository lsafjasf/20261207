// Package engine implements the preference-correction workflow: graph-based
// impact location, lease-aware diff reconciliation, exception retention in
// the pending-recompute list, JSON-recorded corrections/locks/rollback
// points, append-only sent history and rollback execution.
package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/lsafjasf/20261207/internal/graph"
	"github.com/lsafjasf/20261207/internal/mock"
	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

// Scenario object identifiers shared by the mock scenario, demo and tests.
const (
	UserID           = mock.UserID
	PreferenceKey    = mock.PreferenceKey
	RootPreferenceID = "pref:" + mock.UserID + ":" + mock.PreferenceKey

	NodeSummaryWeekly = "summary:u-1001:weekly"
	NodeRecArticles   = "rec:u-1001:articles"
	NodeRecVideos     = "rec:u-1001:videos"
	NodeCacheSummary  = "cache:u-1001:summary-weekly"
	NodeCacheArticles = "cache:u-1001:rec-articles"
	NodeCacheVideos   = "cache:u-1001:rec-videos"
	NodeDigestW48     = "digest:u-1001:w48"
	NodeDeliveryW48   = "delivery:u-1001:w48"

	LockSummaryWeekly = "lock-summary-weekly"
	LockCacheArticles = "lock-cache-articles"

	OldTopic = mock.OldTopic
	NewTopic = mock.NewTopic
)

// Sentinel errors mapped to HTTP status codes by the API layer.
var (
	ErrNotFound = errors.New("engine: not found")
	ErrConflict = errors.New("engine: conflict")
	ErrInvalid  = errors.New("engine: invalid request")
)

// Clock is a injectable time source for deterministic demos and tests.
type Clock func() time.Time

// Engine wires the store, mock source and clock.
type Engine struct {
	store *store.Store
	mock  *mock.Source
	now   Clock
}

// New opens (or creates) the JSON store in dir and builds an engine.
func New(dir string, src *mock.Source, now Clock) (*Engine, error) {
	st, err := store.Open(dir)
	if err != nil {
		return nil, err
	}
	if src == nil {
		src = mock.New()
	}
	if now == nil {
		now = time.Now
	}
	return &Engine{store: st, mock: src, now: now}, nil
}

// Store exposes the persistence layer (read views and diagnostics).
func (e *Engine) Store() *store.Store { return e.store }

// Mock exposes the local mock source (fault toggling).
func (e *Engine) Mock() *mock.Source { return e.mock }

func (e *Engine) currentTime() time.Time { return e.now() }

// RenderPreference renders the preference root object content.
func RenderPreference(value string, version int) string {
	return fmt.Sprintf("%s=%s · 偏好版本 v%d", PreferenceKey, value, version)
}

func fingerprint(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte("|"))
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func preview(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// appendHistory adds one append-only history event inside a store update.
func appendHistory(st *store.State, now time.Time, typ, objectID, summary string, payload map[string]any) model.HistoryEvent {
	ev := model.HistoryEvent{
		ID:       fmt.Sprintf("evt-%04d", st.Seq+1),
		Seq:      len(st.History) + 1,
		At:       now,
		Type:     typ,
		ObjectID: objectID,
		Summary:  summary,
		Payload:  payload,
	}
	st.Seq++
	st.History = append(st.History, ev)
	return ev
}

// latestLock returns the most recently acquired lock record for objectID.
func latestLock(st *store.State, objectID string) *model.Lock {
	var found *model.Lock
	for i := range st.Locks {
		l := &st.Locks[i]
		if l.ObjectID != objectID {
			continue
		}
		if found == nil || l.AcquiredAt.After(found.AcquiredAt) {
			found = l
		}
	}
	return found
}

// leaseCheck builds the auditable lease view and normalises expired status.
func leaseCheck(st *store.State, l *model.Lock, now time.Time) model.LeaseCheck {
	active := l.Active(now)
	if l.Status == model.LockStatusActive && !active {
		l.Status = model.LockStatusExpired
	}
	return model.LeaseCheck{
		LockID: l.ID, ObjectID: l.ObjectID, Owner: l.Owner, Status: l.Status,
		AcquiredAt: l.AcquiredAt, ExpiresAt: l.ExpiresAt, Active: active,
	}
}

// cacheTarget resolves the object a cache node mirrors via its caches edge.
func cacheTarget(g *graph.Graph, cacheID string) string {
	for _, e := range g.OutgoingEdges(cacheID) {
		if e.Type == "caches" {
			return e.To
		}
	}
	return ""
}

// buildFor recomputes one node's content from the current preference. Cache
// nodes mirror the current content of their referenced target, which keeps
// cache refresh graph-order consistent with the reconciliation pass.
func (e *Engine) buildFor(st *store.State, n graph.Node, pref *model.Preference) (string, error) {
	switch n.Builder {
	case "pref":
		return RenderPreference(pref.Value, pref.Version), nil
	case "summary.weekly":
		return e.mock.BuildSummary(pref.Value, pref.Version)
	case "rec.articles":
		return e.mock.BuildArticles(pref.Value, pref.Version)
	case "rec.videos":
		return e.mock.BuildVideos(pref.Value, pref.Version)
	case "cache.mirror":
		targetID := cacheTarget(st.Graph, n.ID)
		if targetID == "" {
			return "", fmt.Errorf("cache node %s has no caches edge", n.ID)
		}
		target := st.Objects[targetID]
		if target == nil {
			return "", fmt.Errorf("cache target %s missing", targetID)
		}
		return target.Content, nil
	default:
		return "", fmt.Errorf("node %s has no recompute builder %q", n.ID, n.Builder)
	}
}
