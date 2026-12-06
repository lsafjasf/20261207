package mocksource

import (
	"context"
	"net/http/httptest"
	"testing"
)

func newTestClient(t *testing.T) (*Client, *Server) {
	t.Helper()
	srv := NewServer("")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	client, err := NewClient(ts.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client, srv
}

func TestStatusTemplateDiffAndRunNumbers(t *testing.T) {
	client, _ := newTestClient(t)
	ctx := context.Background()

	st, err := client.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Status != "ok" || st.RunNo != 1 || st.Revision != Revision {
		t.Fatalf("unexpected status %+v", st)
	}

	tpl, err := client.FetchTemplate(ctx, "go.mod")
	if err != nil {
		t.Fatalf("FetchTemplate: %v", err)
	}
	if tpl.RunNo != 2 || tpl.RevTo != Revision || tpl.Body == "" {
		t.Fatalf("unexpected template %+v", tpl)
	}

	diff, err := client.Diff(ctx, "go.mod", tpl.RevFrom)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if !diff.Changed || diff.RunNo <= tpl.RunNo || diff.RevTo != Revision {
		t.Fatalf("unexpected diff %+v", diff)
	}

	rc, err := VerifyRuns(st.RunNo, []int64{tpl.RunNo, tpl.RunNo + 1}, 0)
	if err != nil {
		t.Fatalf("VerifyRuns: %v", err)
	}
	if !rc.Monotonic {
		t.Fatalf("expected monotonic run check, got %s", rc)
	}
}

func TestVerifyRunsRejectsRegression(t *testing.T) {
	if _, err := VerifyRuns(5, []int64{6, 7}, 7); err == nil {
		t.Fatal("expected error when run number fails to advance past manifest")
	}
	if _, err := VerifyRuns(3, []int64{2}, 0); err == nil {
		t.Fatal("expected error for non-monotonic fetch run")
	}
}

func TestNewClientRejectsNonLoopback(t *testing.T) {
	if _, err := NewClient("http://10.1.2.3:8080"); err == nil {
		t.Fatal("expected loopback boundary error")
	}
}

func TestUnknownTemplateAndRevision(t *testing.T) {
	client, _ := newTestClient(t)
	ctx := context.Background()
	if _, err := client.FetchTemplate(ctx, "nope"); err == nil {
		t.Fatal("expected not-found error")
	}
	if _, err := client.Diff(ctx, "go.mod", "9999.01.0"); err == nil {
		t.Fatal("expected bad-revision error")
	}
}
