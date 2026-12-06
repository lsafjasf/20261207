package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"flaky-evidence/internal/archive"
	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
	"flaky-evidence/internal/version"
	"flaky-evidence/mock"
)

type demoOptions struct {
	ReportDir   string
	ArchiveRoot string
	ModuleDir   string
}

type demoResult struct {
	Campaigns    []*model.Campaign
	Verification *model.Verification
	Log          string
	ReportDir    string
	ArchiveRoot  string
}

func demoCommand(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	reportDir := fs.String("report-dir", "artifacts", "directory for JSON reports")
	archiveRoot := fs.String("archive", "", "archive root (defaults to <report-dir>/evidence)")
	moduleDir := fs.String("module-dir", ".", "module directory whose code version is bound")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root := *archiveRoot
	if root == "" {
		root = filepath.Join(*reportDir, "evidence")
	}
	_, err := executeDemo(demoOptions{
		ReportDir:   *reportDir,
		ArchiveRoot: root,
		ModuleDir:   *moduleDir,
	})
	return err
}

func executeDemo(opts demoOptions) (*demoResult, error) {
	if opts.ReportDir == "" {
		opts.ReportDir = "artifacts"
	}
	root, err := filepath.Abs(opts.ArchiveRoot)
	if err != nil {
		return nil, err
	}
	reportDir, err := filepath.Abs(opts.ReportDir)
	if err != nil {
		return nil, err
	}
	catalog, err := mock.LoadCatalog()
	if err != nil {
		return nil, err
	}
	if err := catalog.VerifyRegression(); err != nil {
		return nil, fmt.Errorf("local mock regression check: %w", err)
	}
	runner, err := engine.NewRunner(engine.Options{ArchiveRoot: root, ModuleDir: opts.ModuleDir})
	if err != nil {
		return nil, err
	}
	cv := runner.CodeVersion()
	campaigns := make([]*model.Campaign, 0, len(catalog.Scenarios))
	for _, sc := range catalog.Scenarios {
		if sc.Runs <= 0 {
			return nil, fmt.Errorf("scenario %q has no runs", sc.Name)
		}
		c, err := runner.Run(model.CampaignRequest{
			Caller:  "demo-runner",
			Target:  engine.DefaultTarget,
			Runs:    sc.Runs,
			Profile: sc.Profile,
			Note:    sc.Note,
		})
		if err != nil {
			return nil, fmt.Errorf("scenario %s: %w", sc.Name, err)
		}
		if _, err := archive.SaveCampaign(root, c); err != nil {
			return nil, fmt.Errorf("archive scenario %s: %w", sc.Name, err)
		}
		campaigns = append(campaigns, c)
	}

	flaky := firstVerdict(campaigns, "flaky")
	if flaky == nil {
		return nil, fmt.Errorf("demo did not produce a mixed flaky campaign; check the local mock timing margins")
	}
	digest, err := archive.CampaignDigest(root, flaky.ID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	d, err := engine.RecordDisposition(flaky,
		engine.DecisionConfirmedFlaky,
		"demo-operator",
		"demo archive: mixed outcomes show random/timing/lock fluctuation; human records disposition while automatic verdict remains flaky",
		digest, now)
	if err != nil {
		return nil, err
	}
	ds, err := archive.LoadDispositions(root, flaky.ID)
	if err != nil {
		return nil, err
	}
	ds = append(ds, *d)
	if err := archive.SaveDispositions(root, flaky.ID, ds); err != nil {
		return nil, err
	}
	if err := archive.SetIndexHandlingState(root, flaky.ID, d.HandlingState); err != nil {
		return nil, err
	}

	verification, err := archive.Verify(root)
	if err != nil {
		return nil, err
	}
	res := &demoResult{
		Campaigns:    campaigns,
		Verification: verification,
		ReportDir:    reportDir,
		ArchiveRoot:  root,
	}
	if err := writeDemoReports(res, cv); err != nil {
		return nil, err
	}
	res.Log = buildDemoLog(res, catalog.Scenarios)
	if err := writeJSONLog(filepath.Join(reportDir, "demo-run.log"), res.Log); err != nil {
		return nil, err
	}
	fmt.Print(res.Log)
	if !verification.OK {
		return res, fmt.Errorf("demo archive verification failed")
	}
	return res, nil
}

func firstVerdict(campaigns []*model.Campaign, verdict string) *model.Campaign {
	for _, c := range campaigns {
		if c.Verdict == verdict {
			return c
		}
	}
	return nil
}

func buildDemoLog(res *demoResult, scenarios []mock.Scenario) string {
	var b strings.Builder
	for i, c := range res.Campaigns {
		name := fmt.Sprintf("scenario-%d", i+1)
		if i < len(scenarios) {
			name = scenarios[i].Name
		}
		fmt.Fprintf(&b, "demo %s: id=%s verdict=%s passed=%d failed=%d fingerprint=%s\n",
			name, c.ID, c.Verdict, c.Fluctuation.Passed, c.Fluctuation.Failed,
			version.ShortFingerprint(c.CodeVersion.Fingerprint))
	}
	verification := "failed"
	if res.Verification != nil && res.Verification.OK {
		verification = "ok"
	}
	fmt.Fprintf(&b, "DEMO_OK archive=%s reports=%s campaigns=%d attempts=%d verification=%s\n",
		res.ArchiveRoot, res.ReportDir, len(res.Campaigns), countAttempts(res.Campaigns), verification)
	return b.String()
}

func countAttempts(campaigns []*model.Campaign) int {
	n := 0
	for _, c := range campaigns {
		n += len(c.Attempts)
	}
	return n
}

func writeJSONLog(path, text string) error {
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	return writeFile(path, []byte(text))
}
