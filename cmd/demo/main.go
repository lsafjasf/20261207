// Command demo runs the full rebinding flow against local mock samples and
// prints a traceable summary including failure records and snapshots.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"imagerebind/internal/imagestore"
	"imagerebind/internal/imaging"
	"imagerebind/internal/mockdata"
	"imagerebind/internal/mockmodel"
	"imagerebind/internal/rebind"
	"imagerebind/internal/registry"
)

func main() {
	root := filepath.Join("data", "demo")
	if err := os.RemoveAll(root); err != nil {
		fail(err)
	}
	if err := run(root); err != nil {
		fail(err)
	}
}

func run(root string) error {
	store, err := registry.NewStore(filepath.Join(root, "registry.json"))
	if err != nil {
		return err
	}
	images, err := imagestore.New(filepath.Join(root, "images"))
	if err != nil {
		return err
	}
	model := mockmodel.NewModel(store.FailurePath())
	engine, err := rebind.New(store, images, model, filepath.Join(root, "outbox"))
	if err != nil {
		return err
	}

	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		return err
	}
	regions := []struct {
		id     string
		label  string
		rect   registry.Rect
		locked bool
	}{
		{"r-red", "locked block inside crop", registry.Rect{X: 30, Y: 30, Width: 12, Height: 12}, true},
		{"r-green", "green block inside crop", registry.Rect{X: 40, Y: 40, Width: 16, Height: 14}, false},
		{"r-edge", "edge marker cropped away", registry.Rect{X: 2, Y: 2, Width: 10, Height: 10}, false},
	}
	model.ForceNextFailure()

	for _, sample := range samples {
		imageID := "demo-" + sample.Name
		if _, err := engine.RegisterImage(imageID, base); err != nil {
			return err
		}
		for _, r := range regions {
			if _, err := store.AddRegion(imageID, r.id, r.label, 1, r.rect, r.locked); err != nil {
				return err
			}
		}
		if err := store.Persist(); err != nil {
			return err
		}
		decoded, err := imaging.Decode(sample.Encoded)
		if err != nil {
			return err
		}
		report, err := engine.AddVersion(imageID, decoded)
		if err != nil {
			return err
		}
		printReport(sample.Name, report)
	}

	if err := confirmOneInvalidation(engine, store); err != nil {
		return err
	}
	return verifyArtifacts(store)
}

func printReport(name string, report *rebind.Report) {
	fmt.Printf("\n== sample %s -> version %d, transform=%s ==\n",
		name, report.Image.ToVersion, report.Image.Transform.Kind)
	fmt.Printf("image: hash distance=%d similarity=%.3f\n",
		report.Image.PerceptualDistance, report.Image.Similarity)
	for _, d := range report.Regions {
		fmt.Printf("  region %-8s mapped=%-5v %s -> %s reason=%s\n",
			d.RegionID, d.Mapped, d.StatusBefore, d.StatusAfter, d.Reason)
		if d.Suggestion != nil {
			fmt.Printf("             suggestion=%s conf=%.2f rect=%+v\n",
				d.Suggestion.Label, d.Suggestion.Confidence, d.Suggestion.Rect)
		}
	}
	fmt.Printf("  report: %s\n", report.OutboxPath)
}

func confirmOneInvalidation(engine *rebind.Engine, store *registry.Store) error {
	for _, imageID := range store.ListImages() {
		img, err := store.GetImage(imageID)
		if err != nil {
			return err
		}
		for _, region := range img.Regions {
			if region.Status == registry.StatusInvalid && !region.Locked {
				rect := region.Rect
				rect.X += 2
				if _, err := engine.Confirm(imageID, region.ID, true, rect, "review accepted corrected box"); err != nil {
					return err
				}
				fmt.Printf("\nmanual confirm: accepted %s on %s\n", region.ID, imageID)
				return nil
			}
		}
	}
	fmt.Println("\nmanual confirm: no invalid unlocked region needed confirmation")
	return nil
}

func verifyArtifacts(store *registry.Store) error {
	failures, err := mockmodel.ReadFailures(store.FailurePath())
	if err != nil {
		return err
	}
	for _, imageID := range store.ListImages() {
		img, err := store.GetImage(imageID)
		if err != nil {
			return err
		}
		for id, region := range img.Regions {
			fmt.Printf("verify: %s/%s status=%s snapshots=%d locked=%v\n",
				imageID, id, region.Status, len(region.History), region.Locked)
			if len(region.History) < 2 {
				return fmt.Errorf("region %s/%s missing historical snapshots", imageID, id)
			}
		}
	}
	fmt.Printf("\nverify: failure records=%d\n", len(failures))
	if len(failures) == 0 {
		return fmt.Errorf("expected at least one failure record")
	}
	entries, err := os.ReadDir(filepath.Join("data", "demo", "outbox"))
	if err != nil {
		return err
	}
	fmt.Printf("verify: outbox reports=%d\n", len(entries))
	if len(entries) == 0 {
		return fmt.Errorf("outbox is empty")
	}
	return nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "demo failed:", err)
	os.Exit(1)
}
