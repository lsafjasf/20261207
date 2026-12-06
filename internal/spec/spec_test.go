package spec

import "testing"

func TestValidateAcceptsConventionalConfig(t *testing.T) {
	cfg := &Spec{
		Module:      "example.com/hello-svc",
		GoVersion:   "1.24",
		TargetDir:   "generated/svc",
		Templates:   []string{"go.mod", "main.go"},
		ServiceName: "hello-svc",
		MockBaseURL: "http://127.0.0.1:18099",
		MaxFileMode: 0o644,
		MaxDirMode:  0o755,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
}

func TestValidateRejectsBadInputs(t *testing.T) {
	base := func() *Spec {
		return &Spec{
			Module:      "example.com/svc",
			GoVersion:   "1.24",
			TargetDir:   "out/svc",
			Templates:   []string{"go.mod"},
			ServiceName: "svc",
			MaxFileMode: 0o644,
			MaxDirMode:  0o755,
		}
	}
	cases := []struct {
		name string
		mut  func(*Spec)
	}{
		{"bad module", func(s *Spec) { s.Module = "../escape" }},
		{"bad go version", func(s *Spec) { s.GoVersion = "1.2x" }},
		{"empty templates", func(s *Spec) { s.Templates = nil }},
		{"template traversal", func(s *Spec) { s.Templates = []string{"../x"} }},
		{"absolute template", func(s *Spec) { s.Templates = []string{"/etc/passwd"} }},
		{"duplicate template", func(s *Spec) { s.Templates = []string{"a", "a"} }},
		{"mode overflow", func(s *Spec) { s.MaxFileMode = 0o7777 }},
		{"non loopback mock", func(s *Spec) { s.MockBaseURL = "http://10.0.0.1:80" }},
		{"service name path", func(s *Spec) { s.ServiceName = "a/b" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mut(cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	if _, err := Decode([]byte(`{"module":"a/b","unexpected":true}`)); err == nil {
		t.Fatal("expected unknown-field error")
	}
}

func TestIsLoopbackURL(t *testing.T) {
	good := []string{
		"http://127.0.0.1:18099",
		"http://localhost:18099",
		"http://[::1]:18099",
		"https://localhost",
	}
	for _, u := range good {
		if !IsLoopbackURL(u) {
			t.Errorf("expected %q to be loopback", u)
		}
	}
	bad := []string{"http://10.0.0.1", "ftp://localhost", "http://192.168.1.1:80"}
	for _, u := range bad {
		if IsLoopbackURL(u) {
			t.Errorf("expected %q outside loopback", u)
		}
	}
}
