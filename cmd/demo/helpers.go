package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"code-routing/internal/domain"
	"code-routing/internal/mockdata"
	"code-routing/internal/routing"
	"code-routing/internal/store"
)

func fmtCount(got, want int) string {
	return fmt.Sprintf("got=%d want=%d", got, want)
}

func permDetail(repo *domain.Repository) string {
	if repo == nil {
		return "repo missing"
	}
	return repo.Permission
}

func fragDetail(frag *domain.Fragment) string {
	if frag == nil {
		return "fragment missing"
	}
	return frag.Status
}

func allLanguage(evidence []domain.EvidenceItem, lang string) bool {
	if len(evidence) == 0 {
		return false
	}
	for _, ev := range evidence {
		if ev.Language != lang {
			return false
		}
	}
	return true
}

func evidenceLang(evidence []domain.EvidenceItem) string {
	langs := []string{}
	for _, ev := range evidence {
		langs = append(langs, ev.Language+":"+ev.Symbol)
	}
	return fmt.Sprintf("%v", langs)
}

func hasGapReason(gaps []domain.Gap, reason string) bool {
	for _, gap := range gaps {
		if len(gap.Reason) >= len(reason) && gap.Reason[:len(reason)] == reason {
			return true
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// reloadService builds a fresh service over the same data directory to
// prove JSON persistence restores the full state.
func reloadService(svc *routing.Service, clock domain.Clock) *routing.Service {
	st := store.New(svc.Store().Dir())
	reloaded, err := routing.New(st, &mockdata.Corpus{}, clock)
	must(err)
	return reloaded
}

func writeReport(path string, report *ScenarioReport) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
