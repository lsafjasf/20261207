// Package region loads region-specific expression differences from a
// local mock file. No network access is performed.
package region

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

// Expression describes how a concept is expressed in one region.
type Expression struct {
	Region     string `json:"region"`
	Language   string `json:"language"`
	Salutation string `json:"salutation"`
	DateFormat string `json:"dateFormat"`
	Greeting   string `json:"greeting"`
}

// Mock is a read-only view of the local regional expression table.
type Mock struct {
	mu          sync.RWMutex
	expressions map[string]Expression
}

// LoadMock reads a JSON document of the shape:
//
//	{"expressions":[{"region":"zh-CN", ...}]}
func LoadMock(path string) (*Mock, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read region mock %s: %w", path, err)
	}
	var doc struct {
		Expressions []Expression `json:"expressions"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse region mock %s: %w", path, err)
	}
	mock := &Mock{expressions: map[string]Expression{}}
	for _, expression := range doc.Expressions {
		mock.expressions[expression.Region] = expression
	}
	return mock, nil
}

// Lookup returns the expression for a region.
func (m *Mock) Lookup(region string) (Expression, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	expression, ok := m.expressions[region]
	return expression, ok
}

// Regions returns every region available in the mock.
func (m *Mock) Regions() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	regions := make([]string, 0, len(m.expressions))
	for region := range m.expressions {
		regions = append(regions, region)
	}
	return regions
}
