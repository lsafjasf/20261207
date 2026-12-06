package analyzer

import (
	"fmt"
	"sort"
	"strings"

	"schemamatrix/internal/model"
)

type clientAggregate struct {
	key             string
	clientID        string
	clientVersion   string
	contractVersion string
	requestKind     string
	cases           []analyzedCase
	unknownEnums    int
	highIssues      int
}

func (a *Analyzer) buildMatrix(cases []analyzedCase) ([]model.MatrixVersion, []model.ClientReport) {
	groups := make(map[string]*clientAggregate)
	order := make([]string, 0)
	for _, item := range cases {
		obs := item.observation
		key := obs.ClientVersion + "|" + obs.ContractVersion + "|" + obs.ClientID
		group, exists := groups[key]
		if !exists {
			kind := "legacy_request"
			if obs.ContractVersion == a.contracts.Target.Name {
				kind = "new_contract"
			}
			group = &clientAggregate{
				key:             key,
				clientID:        obs.ClientID,
				clientVersion:   obs.ClientVersion,
				contractVersion: obs.ContractVersion,
				requestKind:     kind,
			}
			groups[key] = group
			order = append(order, key)
		}
		group.cases = append(group.cases, item)
		group.unknownEnums += item.unknownEnums
		group.highIssues += item.highIssues
		if item.unknownEnums > 0 {
			group.requestKind = "missing_enum"
		}
	}

	clientReports := make([]model.ClientReport, 0, len(groups))
	for _, key := range order {
		clientReports = append(clientReports, a.buildClientReport(groups[key]))
	}

	versionGroups := make(map[string][]model.ClientReport)
	versionOrder := make([]string, 0)
	for _, report := range clientReports {
		key := report.ClientVersion + "|" + report.ContractVersion
		if _, exists := versionGroups[key]; !exists {
			versionOrder = append(versionOrder, key)
		}
		versionGroups[key] = append(versionGroups[key], report)
	}

	matrix := make([]model.MatrixVersion, 0, len(versionGroups))
	for _, key := range versionOrder {
		matrix = append(matrix, a.buildVersionRow(key, versionGroups[key]))
	}
	sort.Slice(matrix, func(i, j int) bool {
		if matrix[i].Version != matrix[j].Version {
			return matrix[i].Version < matrix[j].Version
		}
		return matrix[i].ContractVersion < matrix[j].ContractVersion
	})
	return matrix, clientReports
}

func (a *Analyzer) buildClientReport(group *clientAggregate) model.ClientReport {
	issues := make([]model.Issue, 0)
	caseResults := make([]model.Case, 0, len(group.cases))
	requestIDs := make([]string, 0, len(group.cases))
	capturedAt := group.cases[0].observation.CapturedAt
	for _, item := range group.cases {
		issues = append(issues, item.result.Issues...)
		caseResults = append(caseResults, item.result)
		requestIDs = append(requestIDs, item.observation.RequestID)
	}
	sampleCount := len(group.cases)
	compatible := group.highIssues == 0
	risk := "low"
	status := "translated"
	decision := "translate_legacy"
	if group.contractVersion == a.contracts.Target.Name {
		status = "compatible"
		decision = "allow_compatible"
	}
	if sampleCount < a.observations.MinimumSamples {
		risk = "medium"
		status = "insufficient_samples"
		decision = "defer_forced_switch"
	}
	if !compatible {
		risk = "blocked"
		status = "blocked"
		decision = "reject_unknown_enum"
	}
	reason := fmt.Sprintf("样本 %d 条，达到门槛 %d 条，字段与枚举校验通过", sampleCount, a.observations.MinimumSamples)
	if sampleCount < a.observations.MinimumSamples && compatible {
		reason = fmt.Sprintf("样本 %d 条，低于门槛 %d 条；暂缓强制切换", sampleCount, a.observations.MinimumSamples)
	}
	if !compatible {
		reason = fmt.Sprintf("发现 %d 个高严重度问题；请求已隔离，未知值未替换为默认值", len(issues))
	}
	return model.ClientReport{
		ClientID:        group.clientID,
		ClientVersion:   group.clientVersion,
		ContractVersion: group.contractVersion,
		RequestKind:     group.requestKind,
		CapturedAt:      capturedAt,
		SampleCount:     sampleCount,
		RequestIDs:      requestIDs,
		Compatible:      compatible,
		RiskLevel:       risk,
		Status:          status,
		Decision:        decision,
		Reason:          reason,
		Issues:          issues,
		Cases:           caseResults,
	}
}

func (a *Analyzer) buildVersionRow(key string, reports []model.ClientReport) model.MatrixVersion {
	parts := strings.SplitN(key, "|", 2)
	version, contract := parts[0], parts[1]
	sampleCount := 0
	blocked := false
	insufficient := false
	requestKind := "legacy_request"
	if contract == a.contracts.Target.Name {
		requestKind = "new_contract"
	}
	issueCounts := make(map[string]int)
	failures := make([]string, 0)
	evidenceByID := make(map[string]model.Evidence)
	for _, report := range reports {
		sampleCount += report.SampleCount
		if report.RequestKind == "missing_enum" {
			requestKind = "missing_enum"
		}
		if !report.Compatible {
			blocked = true
			failures = append(failures, report.ClientID)
		}
		if report.SampleCount < a.observations.MinimumSamples {
			insufficient = true
		}
		for _, issue := range report.Issues {
			issueCounts[issue.Code]++
		}
		for _, item := range report.Cases {
			for _, evidence := range item.Evidence {
				evidenceByID[evidence.ID] = evidence
			}
		}
	}
	if insufficient && !blocked {
		issueCounts["insufficient_samples"] = len(reports)
	}
	failures = readySort(uniqueStrings(failures))
	risk := "low"
	status := "translated"
	if contract == a.contracts.Target.Name {
		status = "compatible"
	}
	if insufficient {
		risk = "medium"
		status = "insufficient_samples"
	}
	if blocked {
		risk = "blocked"
		status = "blocked"
	}

	threshold := model.Evidence{
		ID:     "EV-CELL-SAMPLE-" + version,
		Kind:   "analysis_check",
		Source: "service.gate",
		At:     a.now(),
		Check:  "version_sample_threshold",
		Result: "satisfied",
		Detail: fmt.Sprintf("版本 %s 样本 %d 条，门槛 %d 条", version, sampleCount, a.observations.MinimumSamples),
		Data: map[string]any{
			"sample_count":     sampleCount,
			"minimum_samples":  a.observations.MinimumSamples,
			"contract_version": contract,
		},
	}
	if sampleCount < a.observations.MinimumSamples {
		threshold.Result = "defer_forced_switch"
		threshold.Detail = fmt.Sprintf("版本 %s 样本 %d 条，低于门槛 %d 条；按版本显示中等风险", version, sampleCount, a.observations.MinimumSamples)
	}
	evidenceByID[threshold.ID] = threshold
	evidence := make([]model.Evidence, 0, len(evidenceByID))
	for _, item := range evidenceByID {
		evidence = append(evidence, item)
	}
	sort.Slice(evidence, func(i, j int) bool { return evidence[i].ID < evidence[j].ID })

	return model.MatrixVersion{
		Version:          version,
		ContractVersion:  contract,
		RequestKind:      requestKind,
		SampleCount:      sampleCount,
		CoverageStatus:   "observed",
		RiskLevel:        risk,
		Status:           status,
		FailureClientIDs: failures,
		IssueCounts:      issueCounts,
		ClientReports:    reports,
		Evidence:         evidence,
	}
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func (a *Analyzer) summarize(cases []analyzedCase, clients []model.ClientReport, matrix []model.MatrixVersion, mappingCount int) model.Summary {
	clientIDs := make(map[string]bool)
	unknown := 0
	failures := make(map[string]bool)
	insufficient := 0
	for _, item := range cases {
		clientIDs[item.observation.ClientID] = true
		unknown += item.unknownEnums
	}
	for _, client := range clients {
		if !client.Compatible {
			failures[client.ClientID] = true
		}
		if client.ContractVersion == a.contracts.Source.Name && client.Compatible && client.SampleCount < a.observations.MinimumSamples {
			insufficient++
		}
	}
	highRisk := 0
	for _, version := range matrix {
		if version.RiskLevel == "blocked" || version.RiskLevel == "high" {
			highRisk++
		}
	}
	return model.Summary{
		ClientCount:             len(clientIDs),
		ObservationCount:        len(cases),
		MappingCount:            mappingCount,
		UnknownEnumCount:        unknown,
		FailureClientCount:      len(failures),
		InsufficientClientCount: insufficient,
		HighRiskVersionCount:    highRisk,
	}
}
