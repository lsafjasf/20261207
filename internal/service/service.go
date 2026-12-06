package service

import (
	"fmt"

	"nlqsql/internal/audit"
	"nlqsql/internal/catalog"
	"nlqsql/internal/model"
	"nlqsql/internal/nlp"
	"nlqsql/internal/plan"
	"nlqsql/internal/verify"
)

// Service is the application facade used by the HTTP layer.
type Service struct {
	store    *catalog.Store
	parser   *nlp.Parser
	planner  plan.Planner
	verifier *verify.Verifier
	auditor  *audit.Auditor
}

func New(store *catalog.Store, auditor *audit.Auditor) *Service {
	return &Service{
		store:    store,
		parser:   nlp.New(store.Catalog()),
		planner:  plan.New(),
		verifier: verify.New(store),
		auditor:  auditor,
	}
}

// AskResult is returned for a natural-language generation request.
type AskResult struct {
	Query         *model.Query `json:"query"`
	NeedsClarify  bool         `json:"needsClarification"`
	Clarification *Clarify     `json:"clarification,omitempty"`
	QueryFile     string       `json:"queryFile,omitempty"`
	TraceFile     string       `json:"traceFile,omitempty"`
	ArchiveFile   string       `json:"archiveFile,omitempty"`
}

// Clarify describes low-confidence mappings that require a user follow-up.
type Clarify struct {
	Reason  string            `json:"reason"`
	Options map[string]string `json:"candidateMappings"`
	Ask     string            `json:"question"`
}

// Ask runs the full governed NL->SQL pipeline with a complete trace.
func (s *Service) Ask(question string, roles []string) (*AskResult, error) {
	trace := &model.Trace{
		TraceID:   audit.NewID("trace"),
		StartedAt: model.NowUTC(),
		Steps:     []model.TraceStep{},
	}
	addStep := func(stage string, in, out interface{}, notes string) {
		trace.Steps = append(trace.Steps, model.TraceStep{
			Stage: stage, At: model.NowUTC(),
			Input: in, Output: out, Notes: notes,
		})
	}

	c := s.store.Catalog()
	addStep("receive", map[string]any{"question": question, "roles": roles}, nil,
		"接收自然语言问题与调用方角色")

	intent := s.parser.Parse(question)
	addStep("nlp_parse", question, intent,
		fmt.Sprintf("表=%s 聚合层级=%s 最低映射分=%.2f", intent.Table, intent.Grain, intent.MinScore))

	q := &model.Query{
		ID:            audit.NewID("q"),
		Question:      question,
		Intent:        intent,
		SchemaVersion: c.SchemaVersion,
		CatalogHash:   s.store.Hash(),
		Roles:         append([]string(nil), roles...),
		CreatedAt:     model.NowUTC(),
		UpdatedAt:     model.NowUTC(),
		Plans:         []model.Plan{},
	}

	if intent.Table == "" {
		q.Status = model.StatusNeedsClarify
		res := s.persist(q, trace, buildTableClarify())
		return res, nil
	}

	low := lowConfidence(intent)
	if len(low) > 0 {
		q.Status = model.StatusNeedsClarify
		res := s.persist(q, trace, buildFieldClarify(low))
		return res, nil
	}

	sql, err := plan.BuildSQL(c, intent)
	if err != nil {
		q.Status = model.StatusNeedsClarify
		addStep("sql_build", intent, nil, err.Error())
		res := s.persist(q, trace, &Clarify{
			Reason: "sql_build_failed",
			Ask:    err.Error(),
		})
		return res, nil
	}
	q.EditableSQL = sql
	addStep("sql_build", intent, sql, "生成可编辑 SQL")

	plans := s.planner.Plan(c, intent, sql)
	q.Plans = plans
	q.SelectedPlan = plan.Cheapest(plans)
	addStep("cost_plan", sql, plans,
		fmt.Sprintf("产出 %d 个候选执行计划，选中 %s", len(plans), q.SelectedPlan))

	q.Verification = s.verifier.Verify(q, roles)
	addStep("govern_verify", map[string]any{"roles": roles}, q.Verification,
		"字段权限与聚合层级核验")

	q.Status = model.StatusVerified
	if !q.Verification.Valid {
		q.Status = model.StatusDenied
		if q.Verification.Stale {
			q.Status = model.StatusStale
		}
	}

	return s.persist(q, trace, nil), nil
}

func (s *Service) persist(q *model.Query, trace *model.Trace, clarify *Clarify) *AskResult {
	q.Trace = trace
	s.store.SaveQuery(q)
	queryFile, _ := s.auditor.SaveQuery(q, nil)
	traceFile, _ := s.auditor.SaveTrace(trace)
	archiveFile, _ := s.auditor.Archive("trace", trace, nil)
	return &AskResult{
		Query:         q,
		NeedsClarify:  clarify != nil,
		Clarification: clarify,
		QueryFile:     queryFile,
		TraceFile:     traceFile,
		ArchiveFile:   archiveFile,
	}
}

func lowConfidence(in *model.Intent) []model.Mention {
	var out []model.Mention
	for _, m := range in.Mentions {
		if m.FieldName != "" && m.Score < nlp.ConfidenceThreshold {
			out = append(out, m)
		}
	}
	return out
}

func buildFieldClarify(low []model.Mention) *Clarify {
	options := map[string]string{}
	for _, m := range low {
		options[m.Text] = fmt.Sprintf("候选字段=%s（得分 %.2f，%s），请确认或补充业务术语",
			m.FieldName, m.Score, m.MatchedOn)
	}
	return &Clarify{
		Reason:  "low_confidence_mapping",
		Options: options,
		Ask:     "存在低置信度字段映射，请确认候选字段是否符合业务口径后再生成 SQL",
	}
}

func buildTableClarify() *Clarify {
	return &Clarify{
		Reason: "table_unresolved",
		Ask:    "未能识别问题对应的业务表，请明确例如“订单”“产品”或“客户”",
	}
}

// Revalidate re-runs governance checks for an existing query after a
// permission or schema change and archives the diff.
func (s *Service) Revalidate(queryID string, roles []string) (*model.Query, *model.Diff, error) {
	q, ok := s.store.GetQuery(queryID)
	if !ok {
		return nil, nil, fmt.Errorf("查询 %q 不存在", queryID)
	}
	before := *q
	beforePlans := append([]model.Plan(nil), q.Plans...)
	before.Plans = beforePlans

	if roles != nil {
		q.Roles = append([]string(nil), roles...)
	}
	q.CatalogHash = s.store.Hash()
	q.Verification = s.verifier.Verify(q, q.Roles)
	q.Status = model.StatusVerified
	if !q.Verification.Valid {
		q.Status = model.StatusDenied
		if q.Verification.Stale {
			q.Status = model.StatusStale
		}
	}
	s.store.SaveQuery(q)

	diff := s.auditor.DiffQueries(&before, q, "权限/结构变更后重新核验")
	_, _ = s.auditor.SaveQuery(q, diff)
	_, _ = s.auditor.Archive("revalidation", map[string]any{
		"queryId": q.ID, "status": q.Status,
		"verification": q.Verification,
	}, diff)
	return q, diff, nil
}

// RevalidateAll re-checks every stored query, used right after permission
// changes so plans are revalidated immediately.
func (s *Service) RevalidateAll() map[string]*model.Diff {
	results := map[string]*model.Diff{}
	for _, q := range s.store.ListQueries() {
		_, diff, err := s.Revalidate(q.ID, nil)
		if err == nil {
			results[q.ID] = diff
		}
	}
	return results
}
