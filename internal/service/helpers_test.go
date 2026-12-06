package service_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/imaging"
	"redaction-gateway/internal/service"
)

var (
	adminActor    = domain.Actor{ID: "admin-1", Role: domain.RoleAdmin}
	operatorActor = domain.Actor{ID: "operator-1", Role: domain.RoleOperator}
	reviewerActor = domain.Actor{ID: "reviewer-1", Role: domain.RoleReviewer}
	securityActor = domain.Actor{ID: "security-1", Role: domain.RoleSecurity}
	viewerActor   = domain.Actor{ID: "viewer-1", Role: domain.RoleViewer}
)

type recordingModel struct {
	request service.ModelRequest
	called  bool
}

func (m *recordingModel) Invoke(ctx context.Context, request service.ModelRequest) (service.ModelResult, error) {
	m.called = true
	m.request = request
	return service.NewMockModelClient().Invoke(ctx, request)
}

func newTestService(t *testing.T, options ...service.Option) (*service.Service, string) {
	t.Helper()
	directory := t.TempDir()
	application, err := service.New(directory, options...)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}
	return application, directory
}

func sensitiveFixture(t *testing.T) []byte {
	t.Helper()
	data, err := imaging.NewSensitiveFixturePNG()
	if err != nil {
		t.Fatalf("create sensitive fixture: %v", err)
	}
	return data
}

func personalOnlyFixture(t *testing.T) []byte {
	t.Helper()
	data, err := imaging.NewPersonalOnlyFixturePNG()
	if err != nil {
		t.Fatalf("create personal-only fixture: %v", err)
	}
	return data
}

func ingestFixture(t *testing.T, application *service.Service, data []byte, purpose domain.Purpose, actor domain.Actor) *domain.Case {
	t.Helper()
	caseRecord, err := application.Ingest(context.Background(), service.IngestInput{
		Actor:    actor,
		Purpose:  purpose,
		Data:     data,
		Filename: "fixture.png",
	})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	return caseRecord
}

func detectAndConfirm(t *testing.T, application *service.Service, caseID string, actor domain.Actor) *domain.Case {
	t.Helper()
	caseRecord, err := application.Detect(context.Background(), caseID, actor)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	caseRecord, err = application.ConfirmReview(caseID, actor)
	if err != nil {
		t.Fatalf("confirm review: %v", err)
	}
	return caseRecord
}

func readReceiptsFile(t *testing.T, directory string) []domain.Receipt {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(directory, "receipts.json"))
	if err != nil {
		t.Fatalf("read receipts.json: %v", err)
	}
	var receipts []domain.Receipt
	if err := json.Unmarshal(data, &receipts); err != nil {
		t.Fatalf("parse receipts.json: %v", err)
	}
	return receipts
}
