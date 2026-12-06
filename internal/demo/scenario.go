// Package demo runs the uid4-0032 end-to-end scenario as an executable
// specification: seed six preference rows, render the initial personalized
// ranking with explainable anomaly factors, disable pref-hike and write a
// JSON snapshot, delete pref-health and synchronously invalidate reasons,
// then verify tenant isolation, sensitive redaction and snapshot privacy.
package demo

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	prefexplain "prefexplain"
	"prefexplain/internal/domain"
	"prefexplain/internal/service"
	"prefexplain/internal/snapshot"
)

// Options controls a demo run.
type Options struct {
	// Root is the workspace root; snapshots are written under Root/snapshots.
	Root string
	// Now freezes the scenario clock (zero = wall clock).
	Now time.Time
	// RunID overrides the generated correlation id.
	RunID string
	// CleanSnapshots removes Root/snapshots before the run so exactly the
	// two scenario snapshots remain.
	CleanSnapshots bool
}

// Report summarizes a scenario run.
type Report struct {
	Pass          int
	Fail          int
	RunID         string
	SnapshotFiles []string
	Initial       *domain.Result
	Disable       *domain.ActionReport
	Delete        *domain.ActionReport
}

type reporter struct {
	w   io.Writer
	rep *Report
}

func (r *reporter) printf(format string, args ...any) {
	fmt.Fprintf(r.w, format, args...)
}

// check prints a PASS/FAIL line. A non-empty detail is appended after one
// space; callers may include a trailing space in name to reproduce the
// reference transcript's bare invariant lines.
func (r *reporter) check(name string, ok bool, detail string) bool {
	if ok {
		r.rep.Pass++
		fmt.Fprintf(r.w, "[check PASS] %s", name)
		if detail != "" {
			fmt.Fprintf(r.w, " %s", detail)
		}
		fmt.Fprintln(r.w)
		return true
	}
	r.rep.Fail++
	fmt.Fprintf(r.w, "[check FAIL] %s", name)
	if detail != "" {
		fmt.Fprintf(r.w, " | detail=%s", detail)
	}
	fmt.Fprintln(r.w)
	return false
}

func firstLeak(text string, tokens []string) string {
	for _, token := range tokens {
		if token != "" && strings.Contains(text, token) {
			return token
		}
	}
	return ""
}

func findItem(result *domain.Result, candidateID string) *domain.RankedItem {
	for i := range result.Items {
		if result.Items[i].Candidate.ID == candidateID {
			return &result.Items[i]
		}
	}
	return nil
}

func factorReferences(result *domain.Result, preferenceID string) bool {
	for _, item := range result.Items {
		for _, factor := range item.Explanations {
			if factor.PreferenceID == preferenceID {
				return true
			}
		}
	}
	return false
}

func printRankedItem(r *reporter, item domain.RankedItem) {
	r.printf("#%02d %-23sscore=%.4f base=%.2f baseline=#%02d Δ=%+d",
		item.Rank, item.Candidate.ID, item.Score, item.BaseScore,
		item.BaselineRank, item.Delta)
	if len(item.AnomalyTags) > 0 {
		r.printf(" [异常:%s]", strings.Join(item.AnomalyTags, ","))
	}
	r.printf("\n")
	for _, factor := range item.Explanations {
		r.printf("       └─ %s v%d %s contrib=%+.4f uplift=%d",
			factor.PreferenceID, factor.PreferenceVersion, factor.FactorType,
			factor.Contrib, factor.Uplift)
		if factor.Redacted {
			r.printf(" [敏感已脱敏]")
		}
		r.printf("\n")
	}
}

// Run executes the full scenario and writes the transcript to w. It returns
// the report; infrastructure errors are returned while failed invariants are
// counted in Report.Fail.
func Run(w io.Writer, opts Options) (*Report, error) {
	rep := &Report{}
	r := &reporter{w: w, rep: rep}

	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return rep, fmt.Errorf("resolve root: %w", err)
	}
	if opts.CleanSnapshots {
		if err := os.RemoveAll(filepath.Join(root, "snapshots")); err != nil {
			return rep, fmt.Errorf("clean snapshots: %w", err)
		}
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	runID := opts.RunID
	if runID == "" {
		runID = service.NewRunID(now)
	}
	rep.RunID = runID

	svc := service.New(root)
	svc.SetClock(func() time.Time { return now })
	svc.SetRunID(runID)
	if err := svc.LoadMock(prefexplain.MockRankerJSON); err != nil {
		return rep, err
	}

	r.printf("[seed] inserted %d preference rows\n\n", svc.PreferenceCount())

	initial, err := svc.Results("t-demo")
	if err != nil {
		return rep, err
	}
	rep.Initial = initial
	r.printf("== 初始个性化结果（租户 t-demo） (run=%s, engine=%s) ==\n", runID, initial.Engine)
	versionsJSON, _ := json.Marshal(initial.MemoryVersions)
	r.printf("记忆版本: %s\n", versionsJSON)
	for i := 0; i < 6 && i < len(initial.Items); i++ {
		printRankedItem(r, initial.Items[i])
	}

	anomalyParts := make([]string, 0, initial.Anomalies.Count)
	for _, anomaly := range initial.Anomalies.Items {
		anomalyParts = append(anomalyParts, fmt.Sprintf("#%d %s(%s)",
			anomaly.Rank, anomaly.CandidateID, strings.Join(anomaly.Tags, "+")))
	}
	r.printf("[anomaly] 异常项 %d 个： %s\n", initial.Anomalies.Count, strings.Join(anomalyParts, " "))

	anomalyOK := initial.Anomalies.Count == 4
	for _, anomaly := range initial.Anomalies.Items {
		item := findItem(initial, anomaly.CandidateID)
		if item == nil || len(item.Explanations) == 0 {
			anomalyOK = false
		}
	}
	r.check("异常项被保留且带解释因素", anomalyOK,
		fmt.Sprintf("anomalies=%d", initial.Anomalies.Count))

	initialJSON, _ := json.Marshal(initial)
	tdemoTokens := svc.PrivacyTokens("t-demo")
	initialLeak := firstLeak(string(initialJSON), tdemoTokens)
	r.check("初始响应不含其他租户偏好 ", initialLeak == "", initialLeak)

	redactionOK := true
	for _, item := range initial.Items {
		for _, factor := range item.Explanations {
			if factor.FactorType == domain.FactorSensitiveApplied && !factor.Redacted {
				redactionOK = false
			}
		}
	}
	r.check("敏感因素已脱敏 ", redactionOK && initialLeak == "", "")
	r.printf("\n")

	rep.Disable, err = runDisablePhase(r, svc, root)
	if err != nil {
		return rep, err
	}
	r.printf("\n")

	rep.Delete, err = runDeletePhase(r, svc, root)
	if err != nil {
		return rep, err
	}

	files, scanLeaks, scanErr := snapshot.ScanPrivacy(root, tdemoTokens)
	if scanErr != nil {
		return rep, scanErr
	}
	rep.SnapshotFiles = files
	r.check("全部快照文件无跨租户/敏感明文", len(files) == 2 && len(scanLeaks) == 0,
		fmt.Sprintf("snapshot_files=%d", len(files)))

	r.printf("\n================ 快照文件 ================\n")
	for _, file := range files {
		rel, relErr := filepath.Rel(root, file)
		if relErr != nil {
			rel = file
		}
		r.printf(" - %s\n", filepath.ToSlash(rel))
	}
	r.printf("\n")

	if rep.Fail == 0 && rep.Pass > 0 {
		r.printf("DEMO_OK: 场景流程与隐私/同步不变量全部通过\n")
	} else {
		r.printf("DEMO_FAIL: %d 项检查未通过\n", rep.Fail)
	}
	return rep, nil
}
