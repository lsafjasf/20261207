package main

import "time"

const MockUserID = "u-1001"

type SeedData struct {
	Projects   []Project
	Candidates []Candidate
	Memories   []Memory
}

type MockScenario struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	UserID      string `json:"userId"`
	ProjectA    string `json:"sourceProjectId"`
	ProjectB    string `json:"oppositeProjectId"`
	Purpose     string `json:"purpose"`
	Key         string `json:"key"`
	ValueA      string `json:"valueA"`
	ValueB      string `json:"valueB"`
}

func MockScenarios() []MockScenario {
	return []MockScenario{{
		ID:          "opposite-indent",
		Title:       "跨项目相反缩进偏好",
		Description: "同一用户在 Alpha 与 Beta 项目中被本地 mock 产出互相冲突的缩进结论。",
		UserID:      MockUserID,
		ProjectA:    "proj-alpha",
		ProjectB:    "proj-beta",
		Purpose:     "editor_style",
		Key:         "indent_style",
		ValueA:      "2-spaces",
		ValueB:      "tabs",
	}}
}

func timePointer(t time.Time) *time.Time { return &t }

func SeedMockData(now time.Time) SeedData {
	activeFrom := now.Add(-90 * 24 * time.Hour)
	activeUntil := now.Add(365 * 24 * time.Hour)
	oldFrom := now.Add(-180 * 24 * time.Hour)
	oldUntil := now.Add(-7 * 24 * time.Hour)
	futureFrom := now.Add(30 * 24 * time.Hour)
	futureUntil := now.Add(400 * 24 * time.Hour)

	projects := []Project{
		{ID: "proj-alpha", UserID: MockUserID, Name: "Alpha 前端工作台", Status: StatusProjectActive, CreatedAt: now.Add(-90 * 24 * time.Hour)},
		{ID: "proj-beta", UserID: MockUserID, Name: "Beta 移动客户端", Status: StatusProjectActive, CreatedAt: now.Add(-60 * 24 * time.Hour)},
		{ID: "proj-gamma", UserID: MockUserID, Name: "Gamma 全新会话项目", Status: StatusProjectActive, CreatedAt: now.Add(-14 * 24 * time.Hour)},
	}

	alphaSource := Source{
		Kind:       "local_mock",
		Label:      "本地 mock：Alpha 代码风格样本",
		Reference:  "mock://opposite-preferences/alpha-indent",
		Version:    "mock-1",
		Excerpt:    "Alpha 项目约定：TypeScript 与前端代码统一使用 2 个空格缩进。",
		Confidence: 0.96,
	}
	betaSource := Source{
		Kind:       "local_mock",
		Label:      "本地 mock：Beta 代码风格样本",
		Reference:  "mock://opposite-preferences/beta-indent",
		Version:    "mock-1",
		Excerpt:    "Beta 项目约定：Go 与移动端生成代码统一使用 Tab 缩进，和 Alpha 的 2 空格相反。",
		Confidence: 0.97,
	}
	expiredSource := Source{
		Kind:       "local_mock",
		Label:      "本地 mock：Alpha 旧行宽规则",
		Reference:  "mock://opposite-preferences/alpha-line-width",
		Version:    "mock-1",
		Excerpt:    "旧版 Alpha 规范要求最大行宽 80；该结论已过有效期。",
		Confidence: 0.88,
	}

	candidates := []Candidate{
		{
			ID: "cand-alpha-indent", UserID: MockUserID, ProjectID: "proj-alpha",
			Purpose: "editor_style", Key: "indent_style", Value: "2-spaces",
			Title: "Alpha 使用 2 空格缩进", Status: StatusCandidateMerged,
			Validity: TimeRange{ValidFrom: activeFrom, ValidUntil: timePointer(activeUntil)},
			Source:   alphaSource, Confidence: 0.96, CreatedAt: activeFrom, UpdatedAt: now.Add(-89 * 24 * time.Hour),
			DecidedAt: timePointer(now.Add(-89 * 24 * time.Hour)), DecisionActorID: "u-editor", MergedMemoryID: "mem-alpha-indent",
		},
		{
			ID: "cand-beta-indent", UserID: MockUserID, ProjectID: "proj-beta",
			Purpose: "editor_style", Key: "indent_style", Value: "tabs",
			Title: "Beta 使用 Tab 缩进", Status: StatusCandidateMerged,
			Validity: TimeRange{ValidFrom: now.Add(-60 * 24 * time.Hour), ValidUntil: timePointer(activeUntil)},
			Source:   betaSource, Confidence: 0.97, CreatedAt: now.Add(-60 * 24 * time.Hour), UpdatedAt: now.Add(-59 * 24 * time.Hour),
			DecidedAt: timePointer(now.Add(-59 * 24 * time.Hour)), DecisionActorID: "u-editor", MergedMemoryID: "mem-beta-indent",
		},
		{
			ID: "cand-alpha-width", UserID: MockUserID, ProjectID: "proj-alpha",
			Purpose: "editor_style", Key: "max_line_length", Value: "80",
			Title: "Alpha 旧行宽 80", Status: StatusCandidateMerged,
			Validity: TimeRange{ValidFrom: oldFrom, ValidUntil: timePointer(oldUntil)},
			Source:   expiredSource, Confidence: 0.88, CreatedAt: oldFrom, UpdatedAt: oldUntil,
			DecidedAt: timePointer(oldUntil), DecisionActorID: "u-editor", MergedMemoryID: "mem-alpha-width",
		},
		{
			ID: "cand-beta-quotes", UserID: MockUserID, ProjectID: "proj-beta",
			Purpose: "editor_style", Key: "quote_style", Value: "single",
			Title: "Beta 尝试单引号", Status: StatusCandidateRejected,
			Validity:   TimeRange{ValidFrom: now.Add(-20 * 24 * time.Hour), ValidUntil: timePointer(activeUntil)},
			Source:     Source{Kind: "local_mock", Label: "本地 mock：Beta 引号候选", Reference: "mock://opposite-preferences/beta-quotes", Version: "mock-1", Excerpt: "候选建议使用单引号，但团队规范要求双引号。", Confidence: 0.72},
			Confidence: 0.72, CreatedAt: now.Add(-20 * 24 * time.Hour), UpdatedAt: now.Add(-19 * 24 * time.Hour),
			DecidedAt: timePointer(now.Add(-19 * 24 * time.Hour)), DecisionActorID: "u-reviewer", RejectionReason: "团队编辑器规范要求双引号",
		},
		{
			ID: "cand-gamma-future-indent", UserID: MockUserID, ProjectID: "proj-gamma",
			Purpose: "editor_style", Key: "indent_style", Value: "4-spaces",
			Title: "Gamma 未来缩进候选", Status: StatusCandidatePending,
			Validity:   TimeRange{ValidFrom: futureFrom, ValidUntil: timePointer(futureUntil)},
			Source:     Source{Kind: "local_mock", Label: "本地 mock：Gamma 未来样本", Reference: "mock://opposite-preferences/gamma-future", Version: "mock-1", Excerpt: "该候选在未来生效，当前新会话不应采用。", Confidence: 0.64},
			Confidence: 0.64, CreatedAt: now.Add(-2 * 24 * time.Hour), UpdatedAt: now.Add(-2 * 24 * time.Hour),
		},
	}

	memories := []Memory{
		{
			ID: "mem-alpha-indent", UserID: MockUserID, ProjectID: "proj-alpha", Purpose: "editor_style",
			Key: "indent_style", Value: "2-spaces", Status: StatusMemoryActive, Version: 1,
			Validity: TimeRange{ValidFrom: activeFrom, ValidUntil: timePointer(activeUntil)},
			Source:   alphaSource, CandidateID: "cand-alpha-indent",
			CreatedAt: now.Add(-89 * 24 * time.Hour), UpdatedAt: now.Add(-89 * 24 * time.Hour),
		},
		{
			ID: "mem-beta-indent", UserID: MockUserID, ProjectID: "proj-beta", Purpose: "editor_style",
			Key: "indent_style", Value: "tabs", Status: StatusMemoryActive, Version: 1,
			Validity: TimeRange{ValidFrom: now.Add(-60 * 24 * time.Hour), ValidUntil: timePointer(activeUntil)},
			Source:   betaSource, CandidateID: "cand-beta-indent",
			CreatedAt: now.Add(-59 * 24 * time.Hour), UpdatedAt: now.Add(-59 * 24 * time.Hour),
		},
		{
			ID: "mem-alpha-width", UserID: MockUserID, ProjectID: "proj-alpha", Purpose: "editor_style",
			Key: "max_line_length", Value: "80", Status: StatusMemoryActive, Version: 1,
			Validity: TimeRange{ValidFrom: oldFrom, ValidUntil: timePointer(oldUntil)},
			Source:   expiredSource, CandidateID: "cand-alpha-width",
			CreatedAt: oldFrom, UpdatedAt: oldUntil,
		},
	}
	return SeedData{Projects: projects, Candidates: candidates, Memories: memories}
}
