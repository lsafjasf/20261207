package scanner

import (
	"path/filepath"
	"testing"

	"sdkdep/internal/model"
)

func TestScanProjectFindsSelectorAndPackageLevelHits(t *testing.T) {
	catalog := []model.DeprecatedItem{
		{
			Symbol:   "crypto/tls.VersionSSL30",
			Package:  "crypto/tls",
			Severity: model.SeverityHigh,
		},
		{
			Symbol:   "io/ioutil",
			Package:  "io/ioutil",
			Severity: model.SeverityLow,
		},
	}

	root := repoRoot(t)
	project := model.Project{
		ID:       "svc-payment",
		RootPath: "testdata/services/payment-gateway",
	}

	points, err := New(catalog).ScanProject(root, project)
	if err != nil {
		t.Fatalf("ScanProject returned error: %v", err)
	}

	symbols := map[string]bool{}
	for _, point := range points {
		symbols[point.Symbol] = true
		if point.Line <= 0 {
			t.Fatalf("usage point missing line: %+v", point)
		}
	}
	if !symbols["crypto/tls.VersionSSL30"] {
		t.Fatalf("selector hit missing, got %v", symbols)
	}
	if !symbols["io/ioutil"] {
		t.Fatalf("package-level hit missing, got %v", symbols)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return abs
}
