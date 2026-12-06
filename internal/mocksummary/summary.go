// Package mocksummary builds option summaries locally without external services.
package mocksummary

import (
	"fmt"
	"strings"

	"adr-service/internal/adr"
)

type Summarizer struct{}

func New() *Summarizer { return &Summarizer{} }

// Summarize constructs a deterministic summary from the option's own fields.
func (Summarizer) Summarize(opt adr.Option) string {
	parts := []string{fmt.Sprintf("MOCK summary for %q", opt.Name)}
	if opt.Pros != "" {
		parts = append(parts, "pros: "+opt.Pros)
	}
	if opt.Cons != "" {
		parts = append(parts, "cons: "+opt.Cons)
	}
	if opt.Risk != "" {
		parts = append(parts, "risk: "+opt.Risk)
	}
	parts = append(parts, fmt.Sprintf("confidence=%.2f", score(opt)))
	return strings.Join(parts, "; ")
}

// score is a deterministic pseudo-score derived from field lengths.
func score(opt adr.Option) float64 {
	base := float64(len(opt.Pros)+len(opt.Name)) * 0.07
	penalty := float64(len(opt.Cons)+len(opt.Risk)) * 0.05
	v := base - penalty
	if v < 0 {
		v = 0
	}
	if v > 0.95 {
		v = 0.95
	}
	return v
}
