package mock_test

import (
	"testing"

	"memoryreview/internal/domain"
	"memoryreview/internal/mock"
)

func TestBundledFuzzyFixtureLoads(t *testing.T) {
	provider, err := mock.NewFromFile("../../testdata/mock/fuzzy_preferences.json")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	if provider.Len() != 2 {
		t.Fatalf("fixture size = %d", provider.Len())
	}
	entry, err := provider.Get(1)
	if err != nil {
		t.Fatalf("read second entry: %v", err)
	}
	if entry.Sensitivity != domain.SensitivityHigh || entry.AmbiguityReason == "" {
		t.Fatalf("fixture metadata = %+v", entry)
	}
}

func TestInvalidMockEntryIsRejected(t *testing.T) {
	_, err := mock.New([]mock.Entry{{
		UserID:    "user",
		MemoryKey: "key",
		Content:   "content",
		Purpose:   "purpose",
	}})
	if err == nil {
		t.Fatal("mock entry without source should fail")
	}
}
