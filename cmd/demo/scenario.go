package main

import (
	"time"

	"code-routing/internal/domain"
	"code-routing/internal/routing"
)

// ScenarioReport is the JSON report emitted by the demo.
type ScenarioReport struct {
	At              time.Time               `json:"at"`
	DataDir         string                  `json:"data_dir"`
	JSONFiles       map[string]string       `json:"json_files"`
	QueryIDs        []string                `json:"query_ids"`
	RevokeResult    *routing.RevokeResult   `json:"revoke_result,omitempty"`
	ReconcileBefore routing.ReconcileReport `json:"reconcile_before"`
	ReconcileAfter  routing.ReconcileReport `json:"reconcile_after"`
	Total           int                     `json:"total"`
	Failures        int                     `json:"failures"`
	FailureMessages []string                `json:"failure_messages"`
}

type assertion struct {
	report *ScenarioReport
}

func (a *assertion) check(name string, ok bool, detail string) {
	a.report.Total++
	if !ok {
		a.report.Failures++
		if detail != "" {
			name = name + " — " + detail
		}
		a.report.FailureMessages = append(a.report.FailureMessages, name)
	}
}

func runScenario(svc *routing.Service, clock *domain.FakeClock) *ScenarioReport {
	report := &ScenarioReport{
		At: clock.Now(), QueryIDs: []string{}, FailureMessages: []string{},
	}
	a := &assertion{report: report}

	// Phase 1: seed checks — payments repo is inaccessible at start.
	repos := svc.Repositories()
	a.check("mock 含 5 个混合语言仓库", len(repos) == 5,
		fmtCount(len(repos), 5))
	var payments *domain.Repository
	for _, repo := range repos {
		if repo.ID == "repo-payments-go" {
			payments = repo
		}
	}
	a.check("payments 仓库初始权限为 expired",
		payments != nil && payments.Permission == domain.PermExpired,
		permDetail(payments))
	var paymentsFrag *domain.Fragment
	for _, frag := range svc.Fragments() {
		if frag.RepoID == "repo-payments-go" {
			paymentsFrag = frag
		}
	}
	a.check("无权限仓库片段初始即失效",
		paymentsFrag != nil && paymentsFrag.Status == domain.CacheInvalidated,
		fragDetail(paymentsFrag))

	// Phase 2: route every mock question; responses are item-checkable.
	q1, err := svc.Route(routing.QueryRequest{QuestionID: "q-01"})
	must(err)
	report.QueryIDs = append(report.QueryIDs, q1.ID)
	a.check("q-01 命中 checkout Go 证据", len(q1.Evidence) >= 2,
		fmtCount(len(q1.Evidence), 2))
	a.check("q-01 展开跨仓引用", q1.Coverage.CrossRepoCount >= 3,
		fmtCount(q1.Coverage.CrossRepoCount, 3))
	a.check("q-01 保留未解决缺口（payments 不可达/签名差异）",
		q1.Coverage.GapCount >= 2, fmtCount(q1.Coverage.GapCount, 2))
	a.check("q-01 标记为非完全覆盖", !q1.Coverage.FullyCovered, "")

	q2, err := svc.Route(routing.QueryRequest{QuestionID: "q-02"})
	must(err)
	report.QueryIDs = append(report.QueryIDs, q2.ID)
	a.check("q-02 仅返回 python 语言证据", len(q2.Evidence) == 2 &&
		allLanguage(q2.Evidence, domain.LangPython), evidenceLang(q2.Evidence))
	a.check("q-02 完全覆盖", q2.Coverage.FullyCovered, "")

	q3, err := svc.Route(routing.QueryRequest{QuestionID: "q-03"})
	must(err)
	report.QueryIDs = append(report.QueryIDs, q3.ID)
	a.check("q-03 按符号精确命中 ChargePayment",
		len(q3.Evidence) == 1 && q3.Evidence[0].Symbol == "ChargePayment",
		evidenceLang(q3.Evidence))
	foundPaymentsEdge := false
	for _, ref := range q3.CrossRefs {
		if ref.TargetRepo == "repo-payments-go" {
			foundPaymentsEdge = true
			a.check("q-03 跨仓目标不可达被标记", !ref.TargetAvailable, ref.ReferenceID)
		}
	}
	a.check("q-03 包含 payments 跨仓边", foundPaymentsEdge, "")

	// Phase 3: a missing implementation must produce a gap, never a guess.
	q4, err := svc.Route(routing.QueryRequest{QuestionID: "q-04"})
	must(err)
	report.QueryIDs = append(report.QueryIDs, q4.ID)
	a.check("q-04 找不到实现时零证据", len(q4.Evidence) == 0,
		fmtCount(len(q4.Evidence), 0))
	a.check("q-04 记录 implementation_not_found 缺口",
		hasGapReason(q4.Gaps, routing.GapNoImplementation), "")
	a.check("q-04 完全覆盖=false", !q4.Coverage.FullyCovered, "")

	q5, err := svc.Route(routing.QueryRequest{QuestionID: "q-05"})
	must(err)
	report.QueryIDs = append(report.QueryIDs, q5.ID)
	langSet := map[string]bool{}
	for _, ev := range q5.Evidence {
		langSet[ev.Language] = true
	}
	a.check("q-05 跨语言回答含 go 与 typescript 证据",
		langSet[domain.LangGo] && langSet[domain.LangTS], "")

	runLeaseAndRevoke(svc, clock, a, report, q1.ID)
	return report
}
