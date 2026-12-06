package seed

import (
	"path/filepath"
	"testing"

	"mutriage/domain"
	"mutriage/internal/mockassert"
	"mutriage/internal/service"
)

func TestSeedProducesSelfConsistentDemo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	mock := mockassert.New(MockScenarios()...)
	svc := service.New(dir, mock).WithClock(Clock())

	if err := Load(svc); err != nil {
		t.Fatalf("seed load: %v", err)
	}
	if err := svc.Save(); err != nil {
		t.Fatalf("seed save: %v", err)
	}

	// 两轮运行编号分别为 1、2。
	latest, err := svc.LatestRun()
	if err != nil || latest.Number != 2 {
		t.Fatalf("latest run = %+v err=%v", latest, err)
	}

	// 仅未杀死变异进入分诊，且状态可复核。
	triage := svc.ListTriage()
	if len(triage) != 4 {
		t.Fatalf("triage records = %d, want 4", len(triage))
	}
	for _, record := range triage {
		if record.State != domain.TriageOpen {
			t.Fatalf("seeded record %s state = %s, want open", record.ID, record.State)
		}
		if len(record.History) == 0 || len(record.Assertions) == 0 {
			t.Fatalf("record %s lacks reviewable history/assertions", record.ID)
		}
	}

	// 薄弱报告必须能定位到存活率最高的 auth 文件。
	report := svc.WeakAreas()
	if len(report.Areas) != 3 {
		t.Fatalf("weak areas = %d, want 3", len(report.Areas))
	}
	if report.Areas[0].File.Path != "internal/auth/ratelimit.go" {
		t.Fatalf("weakest = %s, want ratelimit.go", report.Areas[0].File.Path)
	}

	// 两个文件版本都保留覆盖率快照，历史不被覆盖。
	pricingV1 := domain.FileVersion{Path: "internal/pricing/discount.go", Version: "v1", SHA256: shaPricing1}
	pricingV2 := domain.FileVersion{Path: "internal/pricing/discount.go", Version: "v2", SHA256: shaPricing2}
	if len(svc.CoverageHistory(pricingV1)) != 1 || len(svc.CoverageHistory(pricingV2)) != 1 {
		t.Fatal("per-version coverage snapshots not retained")
	}

	// 状态可从 JSON 完整恢复。
	restored := service.New(dir, mock).WithClock(Clock())
	found, err := restored.Load()
	if err != nil || !found {
		t.Fatalf("reload found=%v err=%v", found, err)
	}
	if len(restored.ListMutants()) != len(svc.ListMutants()) {
		t.Fatal("mutant count differs after reload")
	}
}
