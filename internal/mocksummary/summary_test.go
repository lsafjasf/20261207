package mocksummary

import (
	"strings"
	"testing"

	"adr-service/internal/adr"
)

func TestSummarizeIsLocalAndDeterministic(t *testing.T) {
	s := New()
	opt := adr.Option{ID: "o1", Name: "Kafka", Pros: "fast", Cons: "ops heavy"}

	first := s.Summarize(opt)
	second := s.Summarize(opt)
	if first != second {
		t.Fatal("mock summary must be deterministic")
	}
	if !strings.Contains(first, "MOCK summary") || !strings.Contains(first, "Kafka") {
		t.Fatalf("summary should be built locally from option fields: %q", first)
	}
}
