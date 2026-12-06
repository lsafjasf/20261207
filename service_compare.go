package pdfremap

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Compare runs the mapping from one version to another. Pending and resolved
// review entries are stored and mirrored to the JSON review file.
func (service *Service) Compare(docID, fromVersion, toVersion string) (*MappingReport, error) {
	service.mu.Lock()
	defer service.mu.Unlock()

	oldVersion, err := service.lookupVersion(docID, fromVersion)
	if err != nil {
		return nil, err
	}
	newVersion, err := service.lookupVersion(docID, toVersion)
	if err != nil {
		return nil, err
	}

	report := CompareVersions(oldVersion, newVersion, service.reviewDecisions())
	for entryIndex := range report.ReviewEntries {
		entry := report.ReviewEntries[entryIndex]
		if existing, ok := service.reviews[entry.ReviewID]; ok {
			entry.Decision = existing.Decision
			entry.ResolvedAt = existing.ResolvedAt
			entry.Note = existing.Note
		}
		service.reviews[entry.ReviewID] = &entry
		report.ReviewEntries[entryIndex] = entry
	}
	if err := service.persistReviewsLocked(); err != nil {
		return nil, err
	}
	service.reports[reportKey(docID, fromVersion, toVersion)] = report
	return cloneReport(report), nil
}

// GetReport returns a previously computed mapping report.
func (service *Service) GetReport(docID, fromVersion, toVersion string) (*MappingReport, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	report, ok := service.reports[reportKey(docID, fromVersion, toVersion)]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneReport(report), nil
}

// ConfirmReview records a human decision. Unmappable references keep their old
// value; approved anchor reuse is applied on the next comparison.
func (service *Service) ConfirmReview(reviewID, decision, note string) (*ReviewEntry, error) {
	if decision != DecisionApproved && decision != DecisionRejected {
		return nil, ErrInvalidDecision
	}
	service.mu.Lock()
	defer service.mu.Unlock()

	entry, ok := service.reviews[reviewID]
	if !ok {
		return nil, ErrNotFound
	}
	resolved := time.Now().UTC()
	entry.Decision = decision
	entry.ResolvedAt = &resolved
	entry.Note = note
	if decision == DecisionApproved {
		entry.Status = StatusConfirmedKeep
	}
	if err := service.persistReviewsLocked(); err != nil {
		return nil, err
	}
	copy := *entry
	return &copy, nil
}

// ListReviews returns all review entries, newest first.
func (service *Service) ListReviews() []ReviewEntry {
	service.mu.Lock()
	defer service.mu.Unlock()
	entries := make([]ReviewEntry, 0, len(service.reviews))
	for _, entry := range service.reviews {
		entries = append(entries, *entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].CreatedAt.After(entries[j].CreatedAt)
	})
	return entries
}

func (service *Service) persistReviewsLocked() error {
	if err := service.ensureDataDir(); err != nil {
		return err
	}
	if service.reviewPath == "" {
		return nil
	}
	entries := make([]ReviewEntry, 0, len(service.reviews))
	for _, entry := range service.reviews {
		entries = append(entries, *entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].DocID != entries[j].DocID {
			return entries[i].DocID < entries[j].DocID
		}
		return entries[i].ReviewID < entries[j].ReviewID
	})
	file := ReviewFile{Entries: entries, SavedAt: time.Now().UTC()}
	if len(entries) > 0 {
		file.DocID = entries[0].DocID
	}
	payload, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	tmp := service.reviewPath + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, service.reviewPath)
}

func (service *Service) loadReviews() {
	if service.reviewPath == "" {
		return
	}
	payload, err := os.ReadFile(service.reviewPath)
	if err != nil {
		return
	}
	var file ReviewFile
	if err := json.Unmarshal(payload, &file); err != nil {
		return
	}
	for index := range file.Entries {
		entry := file.Entries[index]
		service.reviews[entry.ReviewID] = &entry
	}
}

func reportKey(docID, fromVersion, toVersion string) string {
	return fmt.Sprintf("%s|%s|%s", docID, fromVersion, toVersion)
}

func dirOf(path string) string {
	return filepath.Dir(path)
}

func cloneReport(report *MappingReport) *MappingReport {
	clone := *report
	clone.ReferenceResults = append([]ReferenceResult(nil), report.ReferenceResults...)
	clone.ReviewEntries = append([]ReviewEntry(nil), report.ReviewEntries...)
	clone.PageMoves = append([]PageMove(nil), report.PageMoves...)
	clone.DeletedPageIDs = append([]string(nil), report.DeletedPageIDs...)
	clone.NewPageIDs = append([]string(nil), report.NewPageIDs...)
	clone.InvalidatedConclusions = append([]ConclusionInvalidation(nil), report.InvalidatedConclusions...)
	return &clone
}
