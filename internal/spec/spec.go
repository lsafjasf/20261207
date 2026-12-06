// Package spec defines the generator configuration and its validation rules.
package spec

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Spec is the validated generator configuration.
type Spec struct {
	Module      string   `json:"module"`
	GoVersion   string   `json:"go_version"`
	TargetDir   string   `json:"target_dir"`
	Templates   []string `json:"templates"`
	ServiceName string   `json:"service_name"`
	MockBaseURL string   `json:"mock_base_url"`
	MaxFileMode uint32   `json:"max_file_mode"`
	MaxDirMode  uint32   `json:"max_dir_mode"`
	BuildVerify bool     `json:"build_verify"`
}

var (
	modulePartRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._\-]*[A-Za-z0-9])?$`)
	versionRE    = regexp.MustCompile(`^1\.[0-9]+(\.[0-9]+)?$`)
)

// Load reads a JSON config file into a Spec.
func Load(path string) (*Spec, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	cfg, err := Decode(raw)
	if err != nil {
		return nil, fmt.Errorf("config %q: %w", path, err)
	}
	return cfg, nil
}

// Decode parses JSON with strict unknown-field rejection and validates it.
func Decode(raw []byte) (*Spec, error) {
	cfg := defaultSpec()
	dec := newStrictDecoder(raw)
	if err := dec.Decode(cfg); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func defaultSpec() *Spec {
	return &Spec{
		GoVersion:   "1.24",
		Templates:   []string{"go.mod", "main.go", "config.yaml", "openapi.yaml"},
		MaxFileMode: 0o644,
		MaxDirMode:  0o755,
	}
}

// Validate enforces repository conventions and the permission boundary.
func (s *Spec) Validate() error {
	var problems []string
	if !validModulePath(s.Module) {
		problems = append(problems, fmt.Sprintf("module %q must be a dot-separated Go module path", s.Module))
	}
	if !versionRE.MatchString(s.GoVersion) {
		problems = append(problems, fmt.Sprintf("go_version %q must look like 1.24", s.GoVersion))
	}
	if s.ServiceName == "" {
		problems = append(problems, "service_name must not be empty")
	} else if filepath.IsAbs(s.ServiceName) || strings.ContainsAny(s.ServiceName, `/\`) {
		problems = append(problems, fmt.Sprintf("service_name %q must be a plain name", s.ServiceName))
	}
	if s.TargetDir == "" {
		problems = append(problems, "target_dir must not be empty")
	}
	if len(s.Templates) == 0 {
		problems = append(problems, "templates must contain at least one entry")
	} else {
		seen := map[string]bool{}
		for _, name := range s.Templates {
			if name == "" || filepath.IsAbs(name) || strings.Contains(name, "..") {
				problems = append(problems, fmt.Sprintf("template %q must be a clean relative name", name))
			}
			if seen[name] {
				problems = append(problems, fmt.Sprintf("template %q listed twice", name))
			}
			seen[name] = true
		}
	}
	if s.MaxFileMode > 0o777 || s.MaxDirMode > 0o777 {
		problems = append(problems, "file/dir modes must stay within 0777")
	}
	if s.MaxDirMode != 0 && s.MaxDirMode&0o111 == 0 {
		problems = append(problems, "max_dir_mode must keep at least one execute bit")
	}
	if s.MockBaseURL != "" && !IsLoopbackURL(s.MockBaseURL) {
		problems = append(problems, "mock_base_url must be a loopback http(s) URL")
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid config:\n  - %s", strings.Join(problems, "\n  - "))
	}
	return nil
}

func validModulePath(module string) bool {
	if module == "" || strings.ContainsAny(module, `\ `) ||
		strings.HasPrefix(module, "/") || strings.HasSuffix(module, "/") {
		return false
	}
	for _, part := range strings.Split(module, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		dot := strings.Split(part, ".")
		for _, p := range dot {
			if !modulePartRE.MatchString(p) {
				return false
			}
		}
	}
	return true
}

// IsLoopbackURL reports whether raw is an http(s) URL on a loopback host.
func IsLoopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}
