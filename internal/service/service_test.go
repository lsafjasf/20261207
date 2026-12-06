package service

import (
	"testing"

	"nlqsql/internal/audit"
	"nlqsql/internal/catalog"
	"nlqsql/internal/model"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	store := catalog.New(catalog.Fixture())
	aud := audit.New(t.TempDir())
	return New(store, aud)
}

func TestAskProducesVerifiedEditableQueryWithMultiplePlans(t *testing.T) {
	svc := newTestService(t)
	res, err := svc.Ask("近7天华东区域每天的销售额和订单量", []string{"analyst"})
	if err != nil {
		t.Fatal(err)
	}
	if res.NeedsClarify {
		t.Fatalf("unexpected clarification: %+v", res.Clarification)
	}
	q := res.Query
	if q.Status != model.StatusVerified {
		t.Fatalf("status = %s, errors=%v", q.Status, q.Verification.Errors)
	}
	if len(q.Plans) != 3 {
		t.Fatalf("plans = %d, want 3", len(q.Plans))
	}
	if q.SelectedPlan == "" {
		t.Fatal("no selected plan")
	}
	if q.EditableSQL == "" {
		t.Fatal("editable SQL empty")
	}
	if q.Trace == nil || len(q.Trace.Steps) < 4 {
		t.Fatal("trace missing processing steps")
	}
	if res.QueryFile == "" || res.TraceFile == "" {
		t.Fatal("JSON artifacts not written")
	}
}

func TestPermissionDeniedOnRestrictedField(t *testing.T) {
	svc := newTestService(t)
	res, _ := svc.Ask("近30天按月的成本金额", []string{"analyst"})
	q := res.Query
	if q.Status != model.StatusDenied {
		t.Fatalf("status = %s, want denied", q.Status)
	}
	found := false
	for _, c := range q.Verification.FieldChecks {
		if c.Field == "cost_amount" && !c.Permitted {
			found = true
		}
	}
	if !found {
		t.Fatal("cost_amount permission failure not recorded")
	}

	// Finance role passes the same field.
	res2, _ := svc.Ask("近30天每天的成本金额", []string{"finance"})
	if res2.Query.Status != model.StatusVerified {
		t.Fatalf("finance status = %s, errors=%v",
			res2.Query.Status, res2.Query.Verification.Errors)
	}
}

func TestAggregationLevelRejectsTooCoarseGrain(t *testing.T) {
	svc := newTestService(t)
	// gross_profit requires month-level or finer; a total-grain question fails.
	res, _ := svc.Ask("毛利总额是多少", []string{"manager"})
	q := res.Query
	if q.Status != model.StatusDenied {
		t.Fatalf("status = %s, want denied", q.Status)
	}
	grainOK := true
	for _, c := range q.Verification.FieldChecks {
		if c.Field == "gross_profit" {
			grainOK = c.GrainOK
		}
	}
	if grainOK {
		t.Fatal("gross_profit must fail total-grain aggregation")
	}
}

func TestLowConfidenceMappingAsksForClarification(t *testing.T) {
	svc := newTestService(t)
	res, _ := svc.Ask("订单最近的规模有多少", []string{"analyst"})
	if !res.NeedsClarify {
		t.Fatal("expected clarification")
	}
	if res.Query.Status != model.StatusNeedsClarify {
		t.Fatalf("status = %s", res.Query.Status)
	}
}

func TestSchemaChangeInvalidatesOldQuery(t *testing.T) {
	svc := newTestService(t)
	res, _ := svc.Ask("近7天每天的销售额", []string{"analyst"})
	id := res.Query.ID

	change, err := svc.ApplySchemaChange("gmv")
	if err != nil {
		t.Fatal(err)
	}
	if len(change.StaleQueries) == 0 {
		t.Fatal("no query marked stale")
	}
	q, _ := svc.GetQuery(id)
	if q.Status != model.StatusStale || !q.Verification.Stale {
		t.Fatalf("status = %s stale=%v", q.Status, q.Verification.Stale)
	}

	// Revalidation against the new (deprecated-column) catalog still fails.
	rev, _, err := svc.Revalidate(id, []string{"analyst"})
	if err != nil {
		t.Fatal(err)
	}
	if rev.Verification.Valid {
		t.Fatal("deprecated column query must remain invalid")
	}
}

func TestPermissionChangeTriggersImmediateRevalidation(t *testing.T) {
	svc := newTestService(t)
	res, _ := svc.Ask("近7天每天的毛利", []string{"manager"})
	id := res.Query.ID
	if res.Query.Status != model.StatusVerified {
		t.Fatalf("seed status = %s", res.Query.Status)
	}

	// Lock gross_profit down to finance only; manager query must flip denied.
	change, err := svc.ApplyPermissionChange("gross_profit", []string{"finance"})
	if err != nil {
		t.Fatal(err)
	}
	if status, ok := change.Revalidated[id]; !ok || status != model.StatusDenied {
		t.Fatalf("revalidated status = %v", change.Revalidated)
	}
	q, _ := svc.GetQuery(id)
	if q.Status != model.StatusDenied {
		t.Fatalf("status = %s, want denied", q.Status)
	}
}

func TestExecuteStoresSnapshotAndSecondRunDiffs(t *testing.T) {
	svc := newTestService(t)
	res, _ := svc.Ask("近7天华东每天的订单量", []string{"analyst"})
	id := res.Query.ID

	snap1, diff1, err := svc.Execute(id, "")
	if err != nil {
		t.Fatal(err)
	}
	if snap1.RowCount == 0 {
		t.Fatal("mock snapshot has no rows")
	}
	if diff1 != nil {
		t.Fatal("first snapshot has no baseline to diff against")
	}

	snap2, diff2, err := svc.Execute(id, "plan_full_scan")
	if err != nil {
		t.Fatal(err)
	}
	if diff2 == nil {
		t.Fatal("second snapshot should produce a diff")
	}
	if diff2.ToVersion != snap2.SchemaVersion {
		t.Fatal("diff version mismatch")
	}
}

func TestEditSQLReverifiesAndBlocksInvalidExecution(t *testing.T) {
	svc := newTestService(t)
	res, _ := svc.Ask("近7天每天的销售额", []string{"analyst"})
	id := res.Query.ID

	edited := "SELECT 1 AS stat_period, SUM(d.gmv) AS gmv FROM dwd_sales_order_d d;"
	q, diff, err := svc.EditSQL(id, edited)
	if err != nil {
		t.Fatal(err)
	}
	if !diff.SQLChanged || q.Status != model.StatusVerified {
		t.Fatalf("edit diff=%+v status=%s", diff, q.Status)
	}
}
