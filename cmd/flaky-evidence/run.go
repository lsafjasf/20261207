package main

import (
	"flag"
	"fmt"
	"path/filepath"

	"flaky-evidence/internal/archive"
	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
	"flaky-evidence/internal/version"
)

func runCommand(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	def := model.DefaultProfile()
	archiveRoot := fs.String("archive", "artifacts/evidence", "archive root directory")
	moduleDir := fs.String("module-dir", ".", "module directory whose code version is bound")
	caller := fs.String("caller", "local-runner", "caller name")
	target := fs.String("target", engine.DefaultTarget, "probe target")
	runs := fs.Int("runs", 12, "number of attempts")
	seed := fs.Int64("seed", def.Seed, "campaign seed")
	rate := fs.Float64("rate", def.RandomFailureRate, "random failure rate [0,1]")
	delayMin := fs.Int("delay-min", def.DelayMinMS, "minimum planned delay in ms")
	delayMax := fs.Int("delay-max", def.DelayMaxMS, "maximum planned delay in ms")
	deadline := fs.Int("deadline", def.DeadlineMS, "timing deadline in ms")
	holdMin := fs.Int("lock-hold-min", def.LockHoldMinMS, "minimum contender lock hold in ms")
	holdMax := fs.Int("lock-hold-max", def.LockHoldMaxMS, "maximum contender lock hold in ms")
	budget := fs.Int("lock-budget", def.LockBudgetMS, "lock acquisition budget in ms")
	sleep := fs.Bool("sleep", def.SleepEnabled, "actually sleep for planned delays")
	note := fs.String("note", "", "campaign note")
	asJSON := fs.Bool("json", false, "print the full campaign JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, err := filepath.Abs(*archiveRoot)
	if err != nil {
		return err
	}
	req := model.CampaignRequest{
		Caller: *caller,
		Target: *target,
		Runs:   *runs,
		Profile: model.Profile{
			Seed:              *seed,
			RandomFailureRate: *rate,
			DelayMinMS:        *delayMin,
			DelayMaxMS:        *delayMax,
			DeadlineMS:        *deadline,
			LockHoldMinMS:     *holdMin,
			LockHoldMaxMS:     *holdMax,
			LockBudgetMS:      *budget,
			SleepEnabled:      *sleep,
		},
		Note: *note,
	}
	runner, err := engine.NewRunner(engine.Options{ArchiveRoot: root, ModuleDir: *moduleDir})
	if err != nil {
		return err
	}
	c, err := runner.Run(req)
	if err != nil {
		return err
	}
	receipt, err := archive.SaveCampaign(root, c)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(map[string]any{"campaign": c, "receipt": receipt})
	}
	fmt.Printf("run id=%s verdict=%s passed=%d failed=%d fingerprint=%s archive=%s\n",
		c.ID, c.Verdict, c.Fluctuation.Passed, c.Fluctuation.Failed,
		version.ShortFingerprint(c.CodeVersion.Fingerprint), c.ArchiveDir)
	for _, signal := range c.Fluctuation.Signals {
		fmt.Println("  " + signal)
	}
	return nil
}
