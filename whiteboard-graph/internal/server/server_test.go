package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"whiteboardgraph/internal/models"
	"whiteboardgraph/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: st}
	return NewMux(svc, ""), st, dir
}

func reqWithRole(method, path, role string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, path, body)
	r.Header.Set("X-User-Role", role)
	r.Header.Set("X-User-Name", "tester")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func createBoard(t *testing.T, h http.Handler) *models.Board {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"name": "迭代流程"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithRole(http.MethodPost, "/api/boards", "owner", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	var b models.Board
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	return &b
}

func uploadExtract(t *testing.T, h http.Handler, boardID string) *models.Board {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("image", "board.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(bytes.Repeat([]byte("whiteboard-photo"), 128))
	_ = writer.Close()

	r := httptest.NewRequest(http.MethodPost,
		"/api/boards/"+boardID+"/extract", &buf)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("X-User-Role", "editor")
	r.Header.Set("X-User-Name", "tester")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("extract status = %d body=%s", rec.Code, rec.Body.String())
	}
	var b models.Board
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	return &b
}

func TestEndToEndExtractMoveConfirmAndArchive(t *testing.T) {
	h, st, dir := newTestServer(t)
	board := createBoard(t, h)
	board = uploadExtract(t, h, board.ID)

	if len(board.Nodes) == 0 || len(board.Edges) == 0 {
		t.Fatal("mock extraction produced no graph")
	}
	firstNode := board.Nodes[0]

	moveBody, _ := json.Marshal(map[string]any{
		"op": "move", "position": models.Point{X: 321, Y: 654},
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithRole(http.MethodPatch,
		"/api/boards/"+board.ID+"/nodes/"+firstNode.ID, "editor",
		bytes.NewReader(moveBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("move status = %d body=%s", rec.Code, rec.Body.String())
	}

	var moved models.Board
	_ = json.Unmarshal(rec.Body.Bytes(), &moved)
	gotNode := moved.Nodes[0]
	if gotNode.Position.X != 321 || gotNode.Position.Y != 654 {
		t.Fatalf("position not updated: %+v", gotNode.Position)
	}
	if gotNode.Original != firstNode.Original {
		t.Fatalf("original coordinates must be retained, got %+v", gotNode.Original)
	}
	if len(gotNode.Changes) != 1 {
		t.Fatalf("expected one position change, got %d", len(gotNode.Changes))
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithRole(http.MethodPost,
		"/api/boards/"+board.ID+"/nodes/"+firstNode.ID+"/status", "reviewer",
		bytes.NewReader(mustJSON(map[string]string{"status": "confirmed"}))))
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm status = %d body=%s", rec.Code, rec.Body.String())
	}

	reloaded, err := st.Get(board.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Nodes[0].Status != models.StatusConfirmed {
		t.Fatal("node not confirmed in archive")
	}
	archived, err := os.ReadFile(filepath.Join(dir, board.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(archived, []byte(`"original"`)) ||
		!bytes.Contains(archived, []byte(`"mock-extractor`)) ||
		!bytes.Contains(archived, []byte(`"audit"`)) {
		t.Fatal("archive missing original coords, extractor version or audit ledger")
	}
	info, _ := os.Stat(filepath.Join(dir, board.ID+".json"))
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("archive perm = %o, want 0600", info.Mode().Perm())
	}
}

func TestViewerCannotMove(t *testing.T) {
	h, _, _ := newTestServer(t)
	board := uploadExtract(t, h, createBoard(t, h).ID)
	body, _ := json.Marshal(map[string]any{
		"op": "move", "position": models.Point{X: 1, Y: 1},
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithRole(http.MethodPatch,
		"/api/boards/"+board.ID+"/nodes/"+board.Nodes[0].ID, "viewer",
		bytes.NewReader(body)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer move status = %d, want 403", rec.Code)
	}
}

func TestUndeterminableEdgeMustBeCorrectedBeforeConfirm(t *testing.T) {
	h, _, _ := newTestServer(t)
	board := uploadExtract(t, h, createBoard(t, h).ID)

	var undetermined *models.Edge
	for _, e := range board.Edges {
		if e.Undeterminable {
			undetermined = e
			break
		}
	}
	if undetermined == nil {
		t.Skip("synthetic graph had no undeterminable edge in this seed")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithRole(http.MethodPost,
		"/api/boards/"+board.ID+"/edges/"+undetermined.ID+"/status", "reviewer",
		bytes.NewReader(mustJSON(map[string]string{"status": "confirmed"}))))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("confirm status = %d, want 400", rec.Code)
	}
}

func TestReShootDoesNotOverwriteConfirmed(t *testing.T) {
	h, _, _ := newTestServer(t)
	board := uploadExtract(t, h, createBoard(t, h).ID)
	target := board.Nodes[0]

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithRole(http.MethodPost,
		"/api/boards/"+board.ID+"/nodes/"+target.ID+"/status", "reviewer",
		bytes.NewReader(mustJSON(map[string]string{"status": "confirmed"}))))
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm failed: %s", rec.Body.String())
	}

	board = uploadExtract(t, h, board.ID)
	if board.RunCounter != 2 || len(board.Runs) != 2 {
		t.Fatalf("expected second run, counter=%d runs=%d", board.RunCounter, len(board.Runs))
	}
	for _, n := range board.Nodes {
		if n.ID == target.ID && n.Status != models.StatusConfirmed {
			t.Fatal("confirmed node lost status after re-shoot")
		}
	}
}

func mustJSON(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}
