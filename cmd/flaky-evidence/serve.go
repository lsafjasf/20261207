package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/server"
	"flaky-evidence/internal/version"
)

func serveCommand(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	rootFlag := fs.String("archive", "artifacts/evidence", "archive root directory")
	moduleDir := fs.String("module-dir", ".", "module directory used for run requests")
	addr := fs.String("addr", "127.0.0.1:8080", "HTTP listen address")
	withDemo := fs.Bool("demo", false, "run the demonstration before serving")
	reportDir := fs.String("report-dir", "", "demo report directory (defaults to the archive parent)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		return err
	}
	if *withDemo {
		dir := *reportDir
		if dir == "" {
			dir = filepath.Dir(root)
		}
		if _, err := executeDemo(demoOptions{
			ReportDir:   dir,
			ArchiveRoot: root,
			ModuleDir:   *moduleDir,
		}); err != nil {
			return err
		}
	}
	runner, err := engine.NewRunner(engine.Options{ArchiveRoot: root, ModuleDir: *moduleDir})
	if err != nil {
		return err
	}
	cv := runner.CodeVersion()
	srv, err := server.New(server.Options{
		ArchiveRoot: root,
		ModuleDir:   *moduleDir,
		Runner:      runner,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "flaky-evidence serving on %s archive=%s fingerprint=%s\n",
		*addr, root, version.ShortFingerprint(cv.Fingerprint))
	return srv.Serve(*addr)
}
