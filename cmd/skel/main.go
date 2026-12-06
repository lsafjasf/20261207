// Command skel is a Go 1.24 standard-library project-skeleton generator.
// It validates configs and directory boundaries, fetches templates from a
// local loopback mock source, shows a dry-run snapshot, applies changes
// transactionally and records provenance plus rollback data in JSON.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"skelgen/internal/engine"
	"skelgen/internal/mocksource"
	"skelgen/internal/plan"
	"skelgen/internal/spec"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "skel:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return fmt.Errorf("missing subcommand")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	switch args[0] {
	case "validate":
		return cmdValidate(args[1:])
	case "plan":
		return cmdPlan(ctx, args[1:])
	case "apply":
		return cmdApply(ctx, args[1:])
	case "rollback":
		return cmdRollback(args[1:])
	case "mock":
		return cmdMock(ctx, args[1:])
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

type commonFlags struct {
	config string
}

func bindCommon(fs *flag.FlagSet) *commonFlags {
	c := &commonFlags{}
	fs.StringVar(&c.config, "config", "examples/config.json", "path to the generator config JSON")
	return c
}

func cmdValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	c := bindCommon(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := spec.Load(c.config)
	if err != nil {
		return err
	}
	fmt.Printf("config %q is valid\n", c.config)
	fmt.Printf("  module=%s go=%s target=%s\n", cfg.Module, cfg.GoVersion, cfg.TargetDir)
	fmt.Printf("  templates=%v file_mode=%#o dir_mode=%#o\n",
		cfg.Templates, cfg.MaxFileMode, cfg.MaxDirMode)
	return nil
}

func cmdPlan(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	c := bindCommon(fs)
	out := fs.String("out", "", "write snapshot JSON to this path (optional)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, snap, _, err := buildSnapshot(ctx, c.config)
	if err != nil {
		return err
	}
	printSnapshot(snap)
	if *out != "" {
		if err := engine.SaveSnapshot(*out, snap); err != nil {
			return err
		}
		fmt.Printf("\nsnapshot written to %s (target untouched: %s)\n", *out, cfg.TargetDir)
	}
	if snap.Blocked {
		return fmt.Errorf("plan contains blocked files; apply will refuse to run")
	}
	return nil
}

func cmdApply(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	c := bindCommon(fs)
	snapOut := fs.String("snapshot", "artifacts/run-snapshot.json", "where to store the result snapshot JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, snap, st, err := buildSnapshot(ctx, c.config)
	if err != nil {
		return err
	}
	printSnapshot(snap)
	if snap.Blocked {
		return fmt.Errorf("refusing to apply: target files were modified")
	}
	manifest, err := engine.Apply(ctx, cfg, snap, engine.Options{
		Revision:          st.Revision,
		StatusRunNo:       st.RunNo,
		RunCheckText:      snap.RunCheck.String(),
		SnapshotPath:      *snapOut,
		BuildVerify:       cfg.BuildVerify,
		SimulateFailAfter: engine.FailAfterFromEnv(),
	})
	if err != nil {
		return err
	}
	fmt.Printf("\napplied run %s; manifest: %s (mode 0600)\n",
		manifest.RunID, engine.ManifestPath(cfg.TargetDir))
	fmt.Printf("snapshot with run evidence: %s\n", *snapOut)
	return nil
}

func cmdRollback(args []string) error {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	dir := fs.String("target", "", "target directory (defaults to config target_dir)")
	cfgPath := fs.String("config", "examples/config.json", "generator config used when -target is empty")
	if err := fs.Parse(args); err != nil {
		return err
	}
	target := *dir
	if target == "" {
		cfg, err := spec.Load(*cfgPath)
		if err != nil {
			return err
		}
		target = cfg.TargetDir
	}
	undone, err := engine.Rollback(target)
	if err != nil {
		return err
	}
	fmt.Printf("rollback complete in %s:\n", target)
	for _, line := range undone {
		fmt.Println("  -", line)
	}
	return nil
}

func cmdMock(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("mock", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:18080", "loopback address to listen on")
	state := fs.String("state", "artifacts/mock-state.txt", "file persisting the run counter")
	if err := fs.Parse(args); err != nil {
		return err
	}
	srv := mocksource.NewServer(*state)
	fmt.Printf("catalog: %v\n", mocksource.TemplateNames())
	return srv.Serve(ctx, *addr)
}

func buildSnapshot(ctx context.Context, cfgPath string) (*spec.Spec, *plan.Snapshot, mocksource.Status, error) {
	cfg, err := spec.Load(cfgPath)
	if err != nil {
		return nil, nil, mocksource.Status{}, err
	}
	client, err := mocksource.NewClient(cfg.MockBaseURL)
	if err != nil {
		return nil, nil, mocksource.Status{}, err
	}
	st, err := client.Status(ctx)
	if err != nil {
		return nil, nil, st, err
	}
	var fetched []mocksource.Template
	var runs []int64
	for _, name := range cfg.Templates {
		tpl, err := client.FetchTemplate(ctx, name)
		if err != nil {
			return nil, nil, st, err
		}
		fetched = append(fetched, tpl)
		runs = append(runs, tpl.RunNo)
	}
	diffs := make([]mocksource.Diff, 0, len(fetched))
	for _, tpl := range fetched {
		diff, err := client.Diff(ctx, tpl.Name, tpl.RevFrom)
		if err != nil {
			return nil, nil, st, err
		}
		if diff.RunNo <= tpl.RunNo {
			return nil, nil, st, fmt.Errorf(
				"diff run_no %d did not advance beyond template fetch %d for %q",
				diff.RunNo, tpl.RunNo, tpl.Name)
		}
		if diff.RevTo != st.Revision {
			return nil, nil, st, fmt.Errorf(
				"diff rev_to %q != status revision %q", diff.RevTo, st.Revision)
		}
		diffs = append(diffs, diff)
	}
	previousMax := int64(0)
	if m, err := engine.LoadManifest(cfg.TargetDir); err == nil {
		previousMax = m.StatusRun
	}
	rc, err := mocksource.VerifyRuns(st.RunNo, runs, previousMax)
	if err != nil {
		return nil, nil, st, err
	}
	var baseline map[string]string
	if m, err := engine.LoadManifest(cfg.TargetDir); err == nil {
		baseline = m.BaselineHashes()
	}
	runID := time.Now().UTC().Format("20060102T150405.000000000Z")
	snap, err := plan.Build(plan.Input{
		Cfg:         cfg,
		Templates:   fetched,
		Status:      st,
		RunCheck:    rc,
		Diffs:       diffs,
		RunID:       runID,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339Nano),
		ExistingSHA: baseline,
	})
	if err != nil {
		return nil, nil, st, err
	}
	return cfg, snap, st, nil
}

func printSnapshot(snap *plan.Snapshot) {
	fmt.Printf("run %s at %s\n", snap.RunID, snap.CreatedAt)
	fmt.Printf("module=%s go=%s target=%s\n", snap.Module, snap.GoVersion, snap.TargetDir)
	fmt.Printf("run evidence: %s\n", snap.RunCheck)
	for _, f := range snap.Files {
		fmt.Printf("  %-12s %-12s mode=%#o sha256=%s size=%d run_no=%d",
			f.Action, f.Name, f.NewMode, f.NewSHA256[:12], f.NewSize, f.RunNo)
		if f.Reason != "" {
			fmt.Printf(" (%s)", f.Reason)
		}
		fmt.Println()
	}
	if snap.Blocked {
		fmt.Println("blocked:")
		for _, reason := range snap.BlockReasons {
			fmt.Println("  -", reason)
		}
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage: skel <subcommand> [flags]

subcommands:
  validate   validate config, dependency versions and permission boundary
  plan       dry-run: fetch templates and print the result snapshot, no writes
  apply      transactionally generate the skeleton, manifest + snapshot JSON
  rollback   restore old values and delete generated files from the manifest
  mock       run the local loopback mock template source
`)
}
