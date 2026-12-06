package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"time"

	"flaky-evidence/internal/archive"
	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
	"flaky-evidence/internal/version"
)

func replayCommand(args []string) error {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	rootFlag := fs.String("archive", "artifacts/evidence", "archive root directory")
	campaign := fs.String("campaign", "", "campaign id")
	attempt := fs.Int("attempt", 0, "attempt index")
	moduleDir := fs.String("module-dir", ".", "module directory used for freshness check")
	strict := fs.Bool("strict", false, "exit non-zero when the replay is stale or mismatched")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *campaign == "" || *attempt < 1 {
		return fmt.Errorf("--campaign and --attempt >= 1 are required")
	}
	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		return err
	}
	current, err := version.Capture(*moduleDir)
	if err != nil {
		return err
	}
	result, err := engine.Replay(root, *campaign, *attempt, current)
	if err != nil {
		return err
	}
	if err := printJSON(result); err != nil {
		return err
	}
	if *strict && !result.OK {
		return fmt.Errorf("replay is not valid: %s", result.Message)
	}
	return nil
}

func verifyCommand(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	rootFlag := fs.String("archive", "artifacts/evidence", "archive root directory")
	out := fs.String("out", "", "optional path for the verification JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		return err
	}
	v, err := archive.Verify(root)
	if err != nil {
		return err
	}
	if *out != "" {
		if err := writeJSONFile(*out, v); err != nil {
			return err
		}
	}
	if err := printJSON(v); err != nil {
		return err
	}
	if !v.OK {
		return fmt.Errorf("archive verification failed")
	}
	return nil
}

func listCommand(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	rootFlag := fs.String("archive", "artifacts/evidence", "archive root directory")
	moduleDir := fs.String("module-dir", ".", "module directory used for freshness checks")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		return err
	}
	idx, err := archive.LoadIndex(root)
	if err != nil {
		return err
	}
	current, err := version.Capture(*moduleDir)
	if err != nil {
		return err
	}
	entries := make([]any, 0, len(idx.Campaigns))
	for _, entry := range idx.Campaigns {
		m, _ := toMap(entry)
		stale, reason := version.Compare(model.CodeVersion{Fingerprint: entry.CodeFingerprint}, current)
		m["stale"] = stale
		m["freshness_reason"] = reason
		entries = append(entries, m)
	}
	return printJSON(map[string]any{
		"campaigns":           entries,
		"count":               len(entries),
		"current_fingerprint": current.Fingerprint,
	})
}

func showCommand(args []string) error {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	rootFlag := fs.String("archive", "artifacts/evidence", "archive root directory")
	campaign := fs.String("campaign", "", "campaign id")
	moduleDir := fs.String("module-dir", ".", "module directory used for freshness check")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *campaign == "" {
		return fmt.Errorf("--campaign is required")
	}
	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		return err
	}
	current, err := version.Capture(*moduleDir)
	if err != nil {
		return err
	}
	c, err := archive.LoadCampaign(root, *campaign)
	if err != nil {
		return err
	}
	return printJSON(campaignView(c, current))
}

func dispositionCommand(args []string) error {
	fs := flag.NewFlagSet("disposition", flag.ContinueOnError)
	rootFlag := fs.String("archive", "artifacts/evidence", "archive root directory")
	campaign := fs.String("campaign", "", "campaign id")
	decision := fs.String("decision", engine.DecisionConfirmedFlaky, "human decision")
	actor := fs.String("actor", "local-operator", "operator name")
	reason := fs.String("reason", "", "reason for the decision")
	moduleDir := fs.String("module-dir", ".", "module directory used for freshness check")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *campaign == "" {
		return fmt.Errorf("--campaign is required")
	}
	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		return err
	}
	current, err := version.Capture(*moduleDir)
	if err != nil {
		return err
	}
	c, err := archive.LoadCampaign(root, *campaign)
	if err != nil {
		return err
	}
	fresh := engine.Freshness(c, current)
	if fresh.Stale {
		return fmt.Errorf("campaign conclusion is expired: %s", fresh.Reason)
	}
	digest, err := archive.CampaignDigest(root, c.ID)
	if err != nil {
		return err
	}
	d, err := engine.RecordDisposition(c, *decision, *actor, *reason, digest, time.Now().UTC())
	if err != nil {
		return err
	}
	ds, err := archive.LoadDispositions(root, c.ID)
	if err != nil {
		return err
	}
	ds = append(ds, *d)
	if err := archive.SaveDispositions(root, c.ID, ds); err != nil {
		return err
	}
	if err := archive.SetIndexHandlingState(root, c.ID, d.HandlingState); err != nil {
		return err
	}
	return printJSON(map[string]any{
		"disposition":    d,
		"handling_state": d.HandlingState,
		"auto_verdict":   c.Verdict,
	})
}
