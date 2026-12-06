package httpsvc

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"imagerebind/internal/imagestore"
	"imagerebind/internal/imaging"
	"imagerebind/internal/mockdata"
	"imagerebind/internal/mockmodel"
	"imagerebind/internal/rebind"
	"imagerebind/internal/registry"
)

func newTestServer(t *testing.T) (*httptest.Server, *rebind.Engine, []mockdata.Sample, []byte) {
	t.Helper()
	dir := t.TempDir()
	store, err := registry.NewStore(filepath.Join(dir, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	images, err := imagestore.New(filepath.Join(dir, "images"))
	if err != nil {
		t.Fatal(err)
	}
	model := mockmodel.NewModel(store.FailurePath())
	model.FailureRate = 0
	engine, err := rebind.New(store, images, model, filepath.Join(dir, "outbox"))
	if err != nil {
		t.Fatal(err)
	}
	base, samples, err := mockdata.BuildSamples()
	if err != nil {
		t.Fatal(err)
	}
	basePNG, err := imaging.Encode(base.Image, "png", 0)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(engine))
	t.Cleanup(srv.Close)
	return srv, engine, samples, basePNG
}

func post(t *testing.T, url string, body []byte) map[string]any {
	t.Helper()
	resp, err := http.Post(url, "application/octet-stream", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		t.Fatalf("POST %s failed: %s", url, resp.Status)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func postJSON(t *testing.T, url string, payload any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(payload)
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		t.Fatalf("POST %s failed: %s", url, resp.Status)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHTTPRegisterVersionAndConfirm(t *testing.T) {
	srv, _, samples, basePNG := newTestServer(t)
	const id = "http-img"

	post(t, srv.URL+"/v1/images?id="+id, basePNG)

	postJSON(t, srv.URL+"/v1/images/"+id+"/regions", map[string]any{
		"id":      "edge",
		"label":   "edge marker",
		"version": 1,
		"rect":    map[string]int{"x": 2, "y": 2, "width": 6, "height": 6},
		"locked":  false,
	})

	var crop []byte
	for _, s := range samples {
		if s.Kind == imaging.KindCrop {
			crop = s.Encoded
		}
	}
	report := post(t, srv.URL+"/v1/images/"+id+"/versions", crop)
	regions, ok := report["regions"].([]any)
	if !ok || len(regions) != 1 {
		t.Fatalf("unexpected report regions: %v", report["regions"])
	}
	first := regions[0].(map[string]any)
	if first["statusAfter"] != string(registry.StatusInvalid) {
		t.Fatalf("cropped region must be invalid: %v", first)
	}

	confirmed := postJSON(t, srv.URL+"/v1/images/"+id+"/regions/edge/confirm", map[string]any{
		"accept": true,
		"rect":   map[string]int{"x": 5, "y": 5, "width": 6, "height": 6},
		"reason": "operator reviewed",
	})
	if confirmed["status"] != string(registry.StatusConfirmed) {
		t.Fatalf("confirmation failed: %v", confirmed)
	}
}

func TestHealth(t *testing.T) {
	srv, _, _, _ := newTestServer(t)
	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %s", resp.Status)
	}
}
