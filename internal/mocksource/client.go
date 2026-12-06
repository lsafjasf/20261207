// Package mocksource is the local mock template source used by the skeleton
// generator. It serves a versioned template catalog, status with a monotonic
// run number, and per-template diffs over loopback HTTP.
package mocksource

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"skelgen/internal/spec"
)

// Client talks to the local mock source.
type Client struct {
	baseURL string
	http    *http.Client
}

// Status is the /status payload. RunNo is allocated per fetch and grows
// monotonically for the lifetime of the mock server.
type Status struct {
	Status         string `json:"status"`
	Revision       string `json:"revision"`
	RunNo          int64  `json:"run_no"`
	TemplatesCount int    `json:"templates_count"`
}

// Template is a fetched template body plus the run number of the fetch.
type Template struct {
	Name    string
	Body    string
	RunNo   int64
	RevFrom string
	RevTo   string
}

// Diff is the /diff payload used to cross-check template evolution.
type Diff struct {
	Name    string   `json:"name"`
	RevFrom string   `json:"rev_from"`
	RevTo   string   `json:"rev_to"`
	Changed bool     `json:"changed"`
	Lines   []string `json:"lines"`
	RunNo   int64    `json:"run_no"`
}

// NewClient validates the loopback boundary before constructing a client.
func NewClient(baseURL string) (*Client, error) {
	if !spec.IsLoopbackURL(baseURL) {
		return nil, fmt.Errorf("mock source %q is outside the loopback permission boundary", baseURL)
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 5 * time.Second},
	}, nil
}

// Status fetches /status and verifies the service reports ready.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var st Status
	if err := c.getJSON(ctx, "/status", &st); err != nil {
		return st, err
	}
	if st.Status != "ok" {
		return st, fmt.Errorf("mock source status is %q, want ok", st.Status)
	}
	if st.RunNo < 1 {
		return st, fmt.Errorf("mock source run_no %d must be positive", st.RunNo)
	}
	return st, nil
}

// FetchTemplate fetches one template and records the fetch run number.
func (c *Client) FetchTemplate(ctx context.Context, name string) (Template, error) {
	path := "/templates/" + url.PathEscape(name)
	var payload struct {
		Name    string `json:"name"`
		Body    string `json:"body"`
		RunNo   int64  `json:"run_no"`
		RevFrom string `json:"rev_from"`
		RevTo   string `json:"rev_to"`
	}
	if err := c.getJSON(ctx, path, &payload); err != nil {
		return Template{}, err
	}
	if payload.Name != name {
		return Template{}, fmt.Errorf("mock returned template %q, want %q", payload.Name, name)
	}
	if payload.RunNo < 1 {
		return Template{}, fmt.Errorf("template %q fetch has invalid run_no %d", name, payload.RunNo)
	}
	return Template{
		Name:    payload.Name,
		Body:    payload.Body,
		RunNo:   payload.RunNo,
		RevFrom: payload.RevFrom,
		RevTo:   payload.RevTo,
	}, nil
}

// Diff fetches the local diff for a template between two revisions.
func (c *Client) Diff(ctx context.Context, name, fromRev string) (Diff, error) {
	path := "/diff?name=" + url.QueryEscape(name) + "&from=" + url.QueryEscape(fromRev)
	var d Diff
	if err := c.getJSON(ctx, path, &d); err != nil {
		return Diff{}, err
	}
	return d, nil
}

func (c *Client) getJSON(ctx context.Context, path string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mock source %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mock source %s: HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("mock source %s: decode: %w", path, err)
	}
	return nil
}

// RunCheck describes the cross-check of status versus fetch run numbers.
type RunCheck struct {
	StatusRunNo int64 `json:"status_run_no"`
	MinFetchNo  int64 `json:"min_fetch_run_no"`
	MaxFetchNo  int64 `json:"max_fetch_run_no"`
	Monotonic   bool  `json:"monotonic"`
}

func (r RunCheck) String() string {
	return "status_run_no=" + strconv.FormatInt(r.StatusRunNo, 10) +
		" fetch_run_no=[" + strconv.FormatInt(r.MinFetchNo, 10) +
		".." + strconv.FormatInt(r.MaxFetchNo, 10) +
		"] monotonic=" + strconv.FormatBool(r.Monotonic)
}
