package service_test

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"os"
	"testing"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/service"
)

func TestEndToEndRedactionAndModelGate(t *testing.T) {
	t.Parallel()

	modelClient := &recordingModel{}
	application, directory := newTestService(t, service.WithModelClient(modelClient))
	fixture := sensitiveFixture(t)

	caseRecord := ingestFixture(t, application, fixture, domain.PurposeModelTraining, operatorActor)
	if caseRecord.PolicyVersion != "v2" {
		t.Fatalf("pinned policy = %q, want v2", caseRecord.PolicyVersion)
	}

	caseRecord, err := application.Detect(context.Background(), caseRecord.ID, operatorActor)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if len(caseRecord.Regions) != 2 {
		t.Fatalf("expected two detected regions, got %d", len(caseRecord.Regions))
	}

	if _, err := application.Redact(context.Background(), caseRecord.ID, operatorActor); !errors.Is(err, domain.ErrWorkflow) {
		t.Fatalf("redact before review confirmation error = %v, want ErrWorkflow", err)
	}

	caseRecord, err = application.ConfirmReview(caseRecord.ID, reviewerActor)
	if err != nil {
		t.Fatalf("confirm review: %v", err)
	}
	caseRecord, err = application.Redact(context.Background(), caseRecord.ID, operatorActor)
	if err != nil {
		t.Fatalf("redact: %v", err)
	}
	if caseRecord.Status != domain.StatusRedacted || caseRecord.Redaction == nil || !caseRecord.Redaction.Success {
		t.Fatalf("redaction state not successful: %+v", caseRecord.Redaction)
	}
	manifest := caseRecord.Redaction.Manifest
	if manifest.PolicyVersion != "v2" || manifest.Purpose != domain.PurposeModelTraining {
		t.Fatalf("manifest policy/purpose = %s/%s", manifest.PolicyVersion, manifest.Purpose)
	}
	if len(manifest.Regions) != 2 || manifest.SafeSHA256 == "" || manifest.SafePath == "" {
		t.Fatalf("manifest missing regions or artifact: %+v", manifest)
	}

	safeData, err := os.ReadFile(manifest.SafePath)
	if err != nil {
		t.Fatalf("read safe artifact: %v", err)
	}
	safeImage, err := png.Decode(bytes.NewReader(safeData))
	if err != nil {
		t.Fatalf("decode safe artifact: %v", err)
	}
	if safeImage.Bounds().Dx() != 320 || safeImage.Bounds().Dy() != 200 {
		t.Fatalf("safe dimensions = %v", safeImage.Bounds())
	}
	if red, green, blue, alpha := safeImage.At(50, 50).RGBA(); red != 0 || green != 0 || blue != 0 || alpha != 65535 {
		t.Fatalf("personal marker was not blacked out: %d %d %d %d", red, green, blue, alpha)
	}

	caseRecord, call, err := application.InvokeModel(context.Background(), caseRecord.ID, "local-mock-model", operatorActor)
	if err != nil {
		t.Fatalf("invoke model after successful redaction: %v", err)
	}
	if call.Status != "succeeded" || call.RedactedSHA256 != manifest.SafeSHA256 {
		t.Fatalf("unexpected model call: %+v", call)
	}
	if !modelClient.called {
		t.Fatal("recording model was not called")
	}
	if bytes.Equal(modelClient.request.ImagePNG, fixture) {
		t.Fatal("model client received the original unredacted image")
	}
	if modelClient.request.Manifest == nil || modelClient.request.Manifest.ID != manifest.ID {
		t.Fatal("model request did not carry the retained redaction manifest")
	}

	receipts := readReceiptsFile(t, directory)
	decisionTypes := make(map[string]bool)
	for _, receipt := range receipts {
		decisionTypes[receipt.Type+":"+receipt.Decision] = true
	}
	if !decisionTypes["redaction_completed:delivered"] {
		t.Fatalf("missing redaction receipt in %#v", receipts)
	}
	if !decisionTypes["model_call_completed:delivered"] {
		t.Fatalf("missing model receipt in %#v", receipts)
	}

	actions := make(map[string]bool)
	for _, snapshot := range caseRecord.History {
		actions[snapshot.Action] = true
		if snapshot.Action != "ingest" && len(snapshot.Regions) != 2 {
			t.Fatalf("snapshot %s did not retain regions: %d", snapshot.Action, len(snapshot.Regions))
		}
	}
	for _, action := range []string{"ingest", "detect", "confirm_review", "redact", "model_invoked"} {
		if !actions[action] {
			t.Fatalf("history missing %s; actions=%v", action, actions)
		}
	}
}
