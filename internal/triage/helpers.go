package triage

import (
	"sort"

	"mutriage/domain"
)

func cloneRecord(in *domain.TriageRecord) domain.TriageRecord {
	out := *in
	out.History = append([]domain.TriageEvent(nil), in.History...)
	out.Assertions = append([]domain.TestResult(nil), in.Assertions...)
	out.Mutant.File = in.Mutant.File
	return out
}

func sortByID(records []domain.TriageRecord) {
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
}
