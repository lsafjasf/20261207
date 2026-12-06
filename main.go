// Command sdkdep drives the Go 1.24 standard library deprecation program:
// scanning usage points, assessing upgrade risk, batching notifications,
// retaining approval history and gating the final decommission.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"sdkdep/internal/app"
	"sdkdep/internal/notify"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "sdkdep:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return fmt.Errorf("missing subcommand")
	}

	root, err := os.Getwd()
	if err != nil {
		return err
	}
	paths := app.Paths{
		Workspace:   root,
		TestData:    root + "/testdata",
		StateDir:    root + "/runtime/state",
		SnapshotDir: root + "/runtime/snapshots",
		ArtifactDir: root + "/artifacts",
	}

	now := time.Now().UTC()
	application := app.New(paths, now, "run-"+now.Format("20060102"))

	switch args[0] {
	case "scan":
		impacts, err := application.Scan()
		if err != nil {
			return err
		}
		printJSON(impacts)

	case "batches":
		impacts, err := application.LoadImpacts()
		if err != nil {
			return err
		}
		_, query, err := application.PlanBatches(impacts)
		if err != nil {
			return err
		}
		printJSON(query)

	case "notify":
		impacts, err := application.LoadImpacts()
		if err != nil {
			return err
		}
		batches, _, err := application.PlanBatches(impacts)
		if err != nil {
			return err
		}
		plan, snapshot, err := application.Notify(batches, impacts)
		if err != nil {
			return err
		}
		printJSON(plan)
		fmt.Fprintf(os.Stderr, "receipt snapshot: %s\n", snapshot)

	case "approve":
		if err := decide(application, args[1:], "approved"); err != nil {
			return err
		}

	case "request-exception":
		if err := requestException(application, args[1:]); err != nil {
			return err
		}

	case "revoke":
		if err := decide(application, args[1:], "revoked"); err != nil {
			return err
		}

	case "mark-upgraded":
		if len(args) < 2 {
			return fmt.Errorf("mark-upgraded requires a project ID")
		}
		service := notify.Service{State: application.State()}
		snapshot, err := service.MarkUpgraded(args[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "upgraded receipt snapshot: %s\n", snapshot)

	case "pending":
		fields, err := application.State().LoadPending()
		if err != nil {
			return err
		}
		printJSON(fields)

	case "gate":
		impacts, err := application.LoadImpacts()
		if err != nil {
			return err
		}
		report, err := application.EvaluateGate(impacts)
		if err != nil {
			return err
		}
		printJSON(report)

	case "run-all":
		if err := runAll(application); err != nil {
			return err
		}

	default:
		usage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
	return nil
}

func runAll(application *app.App) error {
	impacts, err := application.Scan()
	if err != nil {
		return err
	}
	batches, query, err := application.PlanBatches(impacts)
	if err != nil {
		return err
	}
	plan, receiptSnapshot, err := application.Notify(batches, impacts)
	if err != nil {
		return err
	}
	report, err := application.EvaluateGate(impacts)
	if err != nil {
		return err
	}

	summary := map[string]any{
		"batchQuery":      query,
		"notification":    plan,
		"receiptSnapshot": receiptSnapshot,
		"gate":            report,
	}
	printJSON(summary)
	return nil
}

func requestException(application *app.App, args []string) error {
	flags := flag.NewFlagSet("request-exception", flag.ContinueOnError)
	projectID := flags.String("project", "", "project ID")
	symbol := flags.String("symbol", "", "deprecated symbol")
	reason := flags.String("reason", "", "request reason")
	expires := flags.String("expires", "2027-03-01T00:00:00Z", "expiry RFC3339")
	if err := flags.Parse(args); err != nil {
		return err
	}

	expiresAt, err := time.Parse(time.RFC3339, *expires)
	if err != nil {
		return err
	}
	record, snapshot, err := application.ApprovalService().Request(
		*projectID, *symbol, *reason, expiresAt)
	if err != nil {
		return err
	}
	printJSON(record)
	if snapshot != "" {
		fmt.Fprintf(os.Stderr, "approval snapshot: %s\n", snapshot)
	}
	return nil
}

func decide(application *app.App, args []string, status string) error {
	flags := flag.NewFlagSet(status, flag.ContinueOnError)
	projectID := flags.String("project", "", "project ID")
	symbol := flags.String("symbol", "", "deprecated symbol")
	reason := flags.String("reason", "", "decision reason")
	expires := flags.String("expires", "2027-03-01T00:00:00Z", "expiry RFC3339")
	if err := flags.Parse(args); err != nil {
		return err
	}

	expiresAt, err := time.Parse(time.RFC3339, *expires)
	if err != nil {
		return err
	}

	updated, snapshot, err := application.ApprovalService().Decide(
		*projectID, *symbol, status, *reason, expiresAt)
	if err != nil {
		return err
	}
	printJSON(updated)
	fmt.Fprintf(os.Stderr, "approval snapshot: %s\n", snapshot)
	return nil
}

func printJSON(value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		panic(err)
	}
	fmt.Println(string(data))
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: sdkdep <command>

  scan                scan services and write impact_report.json
  batches             print per-batch query output with affected projects
  notify              send a notification round and snapshot receipts
  request-exception   open an exception request with -project -symbol -reason
  approve             approve an exception; previous values are retained
  revoke              revoke an exception; previous values are retained
  mark-upgraded <id>  mark a caller upgraded and stop repeat reminders
  pending             list unknown fields awaiting confirmation
  gate                evaluate the final decommission gate
  run-all             execute scan -> batches -> notify -> gate`)
}
