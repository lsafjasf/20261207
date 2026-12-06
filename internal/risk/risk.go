// Package risk turns scan usage points and multi-version call samples into
// per-project upgrade risk assessments.
package risk

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"sdkdep/internal/model"
)

type severityWeight struct {
	Severity model.Severity
	Weight   int
}

var severityWeights = []severityWeight{
	{model.SeverityHigh, 40},
	{model.SeverityMedium, 22},
	{model.SeverityLow, 10},
}

// Assess builds the ProjectImpact for one project.
func Assess(project model.Project, points []model.UsagePoint,
	catalog []model.DeprecatedItem, samples []model.VersionSample) model.ProjectImpact {

	impact := model.ProjectImpact{
		ProjectID:   project.ID,
		Name:        project.Name,
		Owner:       project.Owner,
		Team:        project.Team,
		GoVersion:   project.GoVer,
		UsagePoints: points,
		Distinct:    map[string]int{},
	}

	itemBySymbol := map[string]model.DeprecatedItem{}
	for _, item := range catalog {
		itemBySymbol[item.Symbol] = item
	}

	maxSeverity := model.SeverityLow
	versions := map[string]bool{}
	for _, point := range points {
		impact.Distinct[point.Symbol]++
		if item, ok := itemBySymbol[point.Symbol]; ok {
			if severityRank(item.Severity) > severityRank(maxSeverity) {
				maxSeverity = item.Severity
			}
			if minGo(item.MinGoVersion) > minGo(project.GoVer) {
				impact.UpgradeBlock = fmt.Sprintf(
					"requires Go %s for %s, project is on %s",
					item.MinGoVersion, item.Replacement, project.GoVer)
			}
		}
	}
	impact.MaxSeverity = maxSeverity

	var calls int64
	for _, sample := range samples {
		if sample.ProjectID != project.ID {
			continue
		}
		calls += sample.CallVolume
		versions[sample.SDKVersion] = true
	}
	impact.TotalCalls = calls
	impact.Versions = sortedKeys(versions)

	impact.RiskScore = score(maxSeverity, len(impact.Distinct), calls,
		project.GoVer, requiredMinGo(points, itemBySymbol))
	impact.RiskLevel = level(impact.RiskScore)
	return impact
}

func score(severity model.Severity, distinct int, calls int64,
	currentGo, requiredGo string) int {

	total := 0
	for _, entry := range severityWeights {
		if entry.Severity == severity {
			total += entry.Weight
			break
		}
	}

	switch {
	case calls >= 1_000_000:
		total += 30
	case calls >= 200_000:
		total += 18
	case calls > 0:
		total += 8
	}

	total += distinct * 5

	gap := minGo(requiredGo) - minGo(currentGo)
	if gap > 0 {
		total += gap * 6
	}
	return total
}

func level(score int) string {
	switch {
	case score >= 75:
		return "critical"
	case score >= 50:
		return "high"
	case score >= 30:
		return "medium"
	default:
		return "low"
	}
}

func requiredMinGo(points []model.UsagePoint, items map[string]model.DeprecatedItem) string {
	required := "1.0"
	for _, point := range points {
		if item, ok := items[point.Symbol]; ok && minGo(item.MinGoVersion) > minGo(required) {
			required = item.MinGoVersion
		}
	}
	return required
}

func severityRank(severity model.Severity) int {
	switch severity {
	case model.SeverityHigh:
		return 3
	case model.SeverityMedium:
		return 2
	default:
		return 1
	}
}

func minGo(version string) int {
	parts := strings.Split(strings.TrimPrefix(version, "go"), ".")
	if len(parts) < 2 {
		return 0
	}
	major, _ := strconv.Atoi(parts[0])
	minor, _ := strconv.Atoi(parts[1])
	return major*100 + minor
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
