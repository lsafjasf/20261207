// Package gate computes the final decommission decision. Unmigrated projects
// block the decommission; valid, unexpired exceptions are reported separately
// and do not count as migration.
package gate

import (
	"fmt"
	"sort"
	"time"

	"sdkdep/internal/approval"
	"sdkdep/internal/model"
)

func Evaluate(impacts []model.ProjectImpact, approvals []model.Approval,
	now func() time.Time) model.GateReport {

	current := now()
	active := approval.ActiveByProject(approvals, current)

	report := model.GateReport{
		GeneratedAt:       current,
		TotalProjects:     len(impacts),
		CanDecommission:   true,
		MigratedProjects:  []string{},
		BlockingProjects:  []string{},
		ExceptionProjects: []string{},
	}

	for _, impact := range impacts {
		if len(impact.UsagePoints) == 0 {
			report.MigratedProjects = append(report.MigratedProjects, impact.ProjectID)
			continue
		}
		if _, ok := active[impact.ProjectID]; ok {
			report.ExceptionProjects = append(report.ExceptionProjects, impact.ProjectID)
			report.CanDecommission = false
			continue
		}
		report.BlockingProjects = append(report.BlockingProjects, impact.ProjectID)
		report.CanDecommission = false
	}

	sort.Strings(report.MigratedProjects)
	sort.Strings(report.BlockingProjects)
	sort.Strings(report.ExceptionProjects)

	switch {
	case len(report.BlockingProjects) > 0:
		report.Reason = fmt.Sprintf(
			"blocked: %d unmigrated project(s) without exception: %v",
			len(report.BlockingProjects), report.BlockingProjects)
	case len(report.ExceptionProjects) > 0:
		report.Reason = fmt.Sprintf(
			"blocked: %d project(s) still rely on an active exception: %v",
			len(report.ExceptionProjects), report.ExceptionProjects)
	default:
		report.Reason = "all projects migrated; decommission allowed"
	}
	return report
}
