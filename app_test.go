package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func newTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	app, err := NewApp(dir)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	return app, dir
}

func requestJSON(t *testing.T, app *App, method, path string, payload any, target any) int {
	t.Helper()
	var body *bytes.Reader
	if payload == nil {
		body = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(raw)
	}
	request := httptest.NewRequest(method, path, body)
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if target != nil && response.Body.Len() > 0 {
		if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
			t.Fatalf("decode response %q: %v", response.Body.String(), err)
		}
	}
	return response.Code
}

func loadPaymentDetail(t *testing.T, app *App) (*Recording, *Draft) {
	t.Helper()
	var detail struct {
		Recording *Recording `json:"recording"`
		Draft     *Draft     `json:"draft"`
	}
	if code := requestJSON(t, app, http.MethodGet, "/api/recordings/rec-payment", nil, &detail); code != http.StatusOK {
		t.Fatalf("recording detail status = %d", code)
	}
	if detail.Recording == nil || detail.Draft == nil {
		t.Fatal("expected seeded recording and draft")
	}
	return detail.Recording, detail.Draft
}

func TestAnalyzeNormalizesWindowMovementAndMergesClicks(t *testing.T) {
	app, _ := newTestApp(t)
	recording, draft := loadPaymentDetail(t, app)
	if len(draft.Steps) != 4 {
		t.Fatalf("steps = %d, want 4", len(draft.Steps))
	}

	var confirm *Step
	for i := range draft.Steps {
		if draft.Steps[i].Title == "确认提交" {
			confirm = &draft.Steps[i]
		}
	}
	if confirm == nil {
		t.Fatal("missing confirm step")
	}
	if confirm.MergedCount != 2 {
		t.Fatalf("merged count = %d, want 2", confirm.MergedCount)
	}
	if len(confirm.ActionTimesMS) != 2 || confirm.ActionTimesMS[0] != 3694 || confirm.ActionTimesMS[1] != 4288 {
		t.Fatalf("action timestamps = %v, want [3694 4288]", confirm.ActionTimesMS)
	}
	if !contains(confirm.SourceFrameIDs, "f-11") || !contains(confirm.SourceFrameIDs, "f-12") {
		t.Fatalf("window-shifted frames missing from merged sources: %v", confirm.SourceFrameIDs)
	}

	seen := map[string]bool{}
	for _, step := range draft.Steps {
		if seen[step.ActionKey] {
			t.Fatalf("duplicate step action key %q", step.ActionKey)
		}
		seen[step.ActionKey] = true
	}

	for _, step := range draft.Steps {
		if len(step.MaskedRegions) > 0 {
			if !step.Screenshot.Masked {
				t.Fatalf("%s has masks but screenshot is not marked masked", step.Title)
			}
			if strings.Contains(step.OCRText, "6222 0100 7788 9012") || strings.Contains(step.OCRText, "finance@qinghe.local") {
				t.Fatalf("sensitive OCR leaked in %s: %s", step.Title, step.OCRText)
			}
		}
		if _, _, err := app.store.AssetPath(step.Screenshot.AssetID); err != nil {
			t.Fatalf("%s screenshot missing: %v", step.Title, err)
		}
	}

	segments := detectSegments(recording.Frames[:5])
	if len(segments) != 2 {
		t.Fatalf("window offset created %d segments, want 2", len(segments))
	}
}

func TestReviewValidateAndArchiveJSON(t *testing.T) {
	app, _ := newTestApp(t)
	_, draft := loadPaymentDetail(t, app)

	var validationResponse struct {
		OK         bool        `json:"ok"`
		Validation *Validation `json:"validation"`
		Draft      *Draft      `json:"draft"`
	}
	if code := requestJSON(t, app, http.MethodPost, "/api/drafts/"+draft.ID+"/validate", nil, &validationResponse); code != http.StatusOK {
		t.Fatalf("validate status = %d", code)
	}
	if validationResponse.OK {
		t.Fatal("initial draft should fail review validation")
	}
	if !hasCheckFail(validationResponse.Validation, "review") {
		t.Fatal("missing review failure")
	}

	if code := requestJSON(t, app, http.MethodPost, "/api/drafts/"+draft.ID+"/review-all", nil, &validationResponse); code != http.StatusOK {
		t.Fatalf("review-all status = %d", code)
	}
	if code := requestJSON(t, app, http.MethodPost, "/api/drafts/"+draft.ID+"/validate", nil, &validationResponse); code != http.StatusOK {
		t.Fatalf("validate status = %d", code)
	}
	if !validationResponse.OK {
		t.Fatal("validation should pass after review")
	}
	if !allChecksPass(validationResponse.Validation) {
		t.Fatal("expected all checks to pass")
	}

	var archived struct {
		Summary     ArchiveSummary `json:"summary"`
		Archive     Archive        `json:"archive"`
		DownloadURL string         `json:"downloadUrl"`
	}
	if code := requestJSON(t, app, http.MethodPost, "/api/drafts/"+draft.ID+"/archive", nil, &archived); code != http.StatusCreated {
		t.Fatalf("archive status = %d", code)
	}
	if archived.Summary.Version != 1 || archived.Summary.StepCount != 4 {
		t.Fatalf("archive summary = %+v", archived.Summary)
	}
	raw, err := os.ReadFile(app.store.ArchivePath(archived.Summary))
	if err != nil {
		t.Fatalf("read archive file: %v", err)
	}
	var onDisk Archive
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("decode archive file: %v", err)
	}
	if onDisk.InstructionVersion != 1 || len(onDisk.Steps) != 4 {
		t.Fatalf("archive file = %+v", onDisk)
	}
	if len(onDisk.Steps[2].PointerEvidence) != 2 {
		t.Fatalf("pointer evidence = %v, want two samples", onDisk.Steps[2].PointerEvidence)
	}

	var history []ArchiveSummary
	if code := requestJSON(t, app, http.MethodGet, "/api/archives", nil, &history); code != http.StatusOK {
		t.Fatalf("archives status = %d", code)
	}
	if len(history) != 2 {
		t.Fatalf("history snapshots = %d, want 2", len(history))
	}

	duplicateCode := requestJSON(t, app, http.MethodPost, "/api/drafts/"+draft.ID+"/archive", nil, nil)
	if duplicateCode != http.StatusConflict {
		t.Fatalf("duplicate archive status = %d, want %d", duplicateCode, http.StatusConflict)
	}
	var failures []Failure
	requestJSON(t, app, http.MethodGet, "/api/failures", nil, &failures)
	if len(failures) < 3 {
		t.Fatalf("failures = %d, expected duplicate archive audit entry", len(failures))
	}
}

func TestStepEditDeleteAndScreenshotRemask(t *testing.T) {
	app, _ := newTestApp(t)
	_, draft := loadPaymentDetail(t, app)
	first, second := draft.Steps[0], draft.Steps[1]

	var patched struct {
		Draft *Draft `json:"draft"`
	}
	code := requestJSON(t, app, http.MethodPatch, "/api/drafts/"+draft.ID+"/steps/"+first.ID, map[string]any{
		"title": "新建审批并进入列表", "description": "核对列表后开始新建。",
	}, &patched)
	if code != http.StatusOK || patched.Draft == nil {
		t.Fatalf("patch status = %d", code)
	}
	if patched.Draft.Version != 2 || patched.Draft.Steps[0].Reviewed {
		t.Fatalf("patched draft version/review = %d/%v", patched.Draft.Version, patched.Draft.Steps[0].Reviewed)
	}

	var uploadResponse struct {
		Draft *Draft `json:"draft"`
	}
	code = uploadReplacement(t, app, draft.ID, second.ID, 960, 600, &uploadResponse)
	if code != http.StatusOK {
		t.Fatalf("upload status = %d", code)
	}
	step := findStep(uploadResponse.Draft, second.ID)
	if step == nil || !step.Screenshot.Replaced || !step.Screenshot.Masked {
		t.Fatalf("replacement screenshot state = %+v", step)
	}
	path, _, err := app.store.AssetPath(step.Screenshot.AssetID)
	if err != nil {
		t.Fatalf("masked screenshot path: %v", err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open masked screenshot: %v", err)
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		t.Fatalf("decode masked screenshot: %v", err)
	}
	mask := second.MaskedRegions[0]
	r, g, b, _ := img.At(mask.X+mask.W/2, mask.Y+mask.H/2).RGBA()
	if r>>8 > 64 || g>>8 > 64 || b>>8 > 64 {
		t.Fatalf("mask pixel not darkened: %d,%d,%d", r>>8, g>>8, b>>8)
	}
	code = requestJSON(t, app, http.MethodDelete, "/api/drafts/"+draft.ID+"/steps/"+draft.Steps[3].ID, nil, &patched)
	if code != http.StatusOK || patched.Draft == nil {
		t.Fatalf("delete status = %d", code)
	}
	if len(patched.Draft.Steps) != 3 || patched.Draft.Steps[2].Position != 3 {
		t.Fatalf("delete/reindex failed: %+v", patched.Draft.Steps)
	}
}

func uploadReplacement(t *testing.T, app *App, draftID, stepID string, width, height int, target any) int {
	t.Helper()
	source := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			source.Set(x, y, color.RGBA{R: 235, G: 243, B: 255, A: 255})
		}
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, source); err != nil {
		t.Fatalf("encode upload: %v", err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("screenshot", "replacement.png")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(pngBytes.Bytes()); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/drafts/"+draftID+"/steps/"+stepID+"/screenshot", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	app.Handler().ServeHTTP(response, request)
	if target != nil && response.Body.Len() > 0 {
		if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
			t.Fatalf("decode upload response: %v", err)
		}
	}
	return response.Code
}

func hasCheckFail(validation *Validation, key string) bool {
	if validation == nil {
		return false
	}
	for _, check := range validation.Checks {
		if check.Key == key && check.Status == "fail" {
			return true
		}
	}
	return false
}

func allChecksPass(validation *Validation) bool {
	if validation == nil {
		return false
	}
	for _, check := range validation.Checks {
		if check.Status != "pass" {
			return false
		}
	}
	return true
}

func contains(items []string, wanted string) bool {
	for _, item := range items {
		if item == wanted {
			return true
		}
	}
	return false
}
