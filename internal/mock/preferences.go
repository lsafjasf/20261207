// Package mock provides deterministic local fuzzy preferences for development
// and end-to-end tests. It performs no network calls and has no external
// dependencies.
package mock

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"memoryreview/internal/domain"
)

// Entry is one fuzzy preference emitted by the local mock source.
type Entry struct {
	UserID          string           `json:"user_id"`
	MemoryKey       string           `json:"memory_key"`
	Content         string           `json:"content"`
	Source          domain.SourceRef `json:"source"`
	Purpose         string           `json:"purpose"`
	Sensitivity     string           `json:"sensitivity"`
	AmbiguityReason string           `json:"ambiguity_reason"`
}

// Provider is an immutable, ordered collection of local mock preferences.
type Provider struct {
	entries []Entry
}

// Default returns the built-in fuzzy preference fixture.
func Default() *Provider {
	entries := []Entry{
		{
			UserID:    "user-demo",
			MemoryKey: "focus_schedule",
			Content:   "可能更喜欢在晚上处理需要专注的工作，但白天开会时除外。",
			Source: domain.SourceRef{
				Kind:    "chat",
				Ref:     "mock-message-1",
				Excerpt: "晚上安静的时候我效率更高，不过有会的时候另说。",
			},
			Purpose:         "为日程建议保留工作节奏偏好",
			Sensitivity:     domain.SensitivityMedium,
			AmbiguityReason: "preference is conditional and not consistently expressed",
		},
		{
			UserID:    "user-demo",
			MemoryKey: "health_allergy",
			Content:   "可能对花生过敏，严重程度与是否接触加工食品尚不确定。",
			Source: domain.SourceRef{
				Kind:    "chat",
				Ref:     "mock-message-2",
				Excerpt: "上次吃了含花生的东西不太舒服，但不确定是不是过敏。",
			},
			Purpose:         "在饮食建议中避免潜在过敏风险",
			Sensitivity:     domain.SensitivityHigh,
			AmbiguityReason: "health-related fuzzy preference requires cautious review",
		},
	}
	return &Provider{entries: entries}
}

// NewFromFile loads a local JSON fixture, or returns the built-in fixture when
// path is empty.
func NewFromFile(path string) (*Provider, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Default(), nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read mock preferences: %w", err)
	}
	var entries []Entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("decode mock preferences: %w", err)
	}
	return New(entries)
}

// New validates and copies an explicit set of mock entries.
func New(entries []Entry) (*Provider, error) {
	copied := make([]Entry, 0, len(entries))
	for i, entry := range entries {
		entry.UserID = strings.TrimSpace(entry.UserID)
		entry.MemoryKey = strings.TrimSpace(entry.MemoryKey)
		entry.Content = strings.TrimSpace(entry.Content)
		entry.Purpose = strings.TrimSpace(entry.Purpose)
		entry.Source.Kind = strings.TrimSpace(entry.Source.Kind)
		entry.Source.Ref = strings.TrimSpace(entry.Source.Ref)
		entry.Source.Excerpt = strings.TrimSpace(entry.Source.Excerpt)
		if entry.UserID == "" || entry.MemoryKey == "" || entry.Content == "" {
			return nil, fmt.Errorf("mock entry %d: user_id, memory_key and content are required", i)
		}
		if entry.Purpose == "" || entry.Source.Kind == "" || entry.Source.Ref == "" {
			return nil, fmt.Errorf("mock entry %d: source and purpose are required", i)
		}
		if entry.Source.Excerpt == "" {
			entry.Source.Excerpt = entry.Content
		}
		rawSensitivity := entry.Sensitivity
		if strings.TrimSpace(rawSensitivity) == "" {
			rawSensitivity = domain.SensitivityMedium
		}
		sensitivity, err := domain.NormalizeSensitivity(rawSensitivity)
		if err != nil {
			return nil, fmt.Errorf("mock entry %d: %w", i, err)
		}
		entry.Sensitivity = sensitivity
		if entry.AmbiguityReason == "" {
			entry.AmbiguityReason = "local mock preference is fuzzy"
		}
		copied = append(copied, entry)
	}
	if len(copied) == 0 {
		return nil, fmt.Errorf("mock preferences cannot be empty")
	}
	return &Provider{entries: copied}, nil
}

// Len reports the fixture size.
func (p *Provider) Len() int {
	if p == nil {
		return 0
	}
	return len(p.entries)
}

// Get returns a copy of one entry.
func (p *Provider) Get(index int) (Entry, error) {
	if p == nil || index < 0 || index >= len(p.entries) {
		return Entry{}, fmt.Errorf("mock preference index %d out of range", index)
	}
	return p.entries[index], nil
}

// List returns a stable copy of all entries.
func (p *Provider) List() []Entry {
	if p == nil {
		return nil
	}
	out := append([]Entry(nil), p.entries...)
	return out
}
