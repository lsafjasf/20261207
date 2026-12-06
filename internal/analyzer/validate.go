package analyzer

import (
	"fmt"

	"schemamatrix/internal/model"
)

func (a *Analyzer) mapLegacy(
	payload map[string]any,
	fields map[string]any,
	issues *[]model.Issue,
	quarantined *[]model.QuarantineValue,
) {
	for _, sourceField := range a.contracts.Source.Fields {
		value, exists := getPath(payload, sourceField.Path)
		targetField, targetExists := lookupField(a.contracts.Target, sourceField.TargetPath)
		issueField := sourceField.TargetPath
		if issueField == "" {
			issueField = sourceField.Path
		}
		if !exists {
			if sourceField.Required {
				addIssue(issues, model.Issue{
					Code:     "missing_required_field",
					Severity: "high",
					Field:    issueField,
					Message:  fmt.Sprintf("来源字段 %s 缺失，未写入默认值", sourceField.Path),
					Action:   "quarantine_missing_value",
				})
			}
			continue
		}
		if len(sourceField.Enum) > 0 {
			candidate, ok := enumValue(value)
			if !ok || !enumContains(sourceField.Enum, candidate) {
				addUnknownEnum(issues, quarantined, sourceField.Path, issueField, value, sourceField.Enum, "来源契约")
				continue
			}
		}
		if sourceField.TargetPath == "" {
			continue
		}

		mapped := value
		if sourceField.Transform == "enum_remap" {
			candidate, _ := enumValue(value)
			enumMap := a.contracts.Source.EnumMaps[sourceField.Path]
			mappedValue, ok := enumMap[candidate]
			if !ok {
				addIssue(issues, model.Issue{
					Code:     "unmapped_enum",
					Severity: "high",
					Field:    issueField,
					Value:    value,
					Message:  fmt.Sprintf("字段 %s 的枚举值 %q 没有目标映射", sourceField.Path, candidate),
					Expected: sourceField.Enum,
					Action:   "quarantine_unmapped_enum",
				})
				*quarantined = append(*quarantined, model.QuarantineValue{
					SourcePath: sourceField.Path,
					Value:      value,
					Reason:     "枚举无目标映射，保持原值并阻断，不替换为默认值",
				})
				continue
			}
			mapped = mappedValue
		}
		if sourceField.Transform == "epoch_millis_to_rfc3339" {
			converted, ok := transformTime(value)
			if !ok {
				addIssue(issues, model.Issue{
					Code:     "invalid_field_value",
					Severity: "high",
					Field:    issueField,
					Value:    value,
					Message:  fmt.Sprintf("字段 %s 无法转换为 RFC 3339", sourceField.Path),
					Action:   "quarantine_invalid_value",
				})
				*quarantined = append(*quarantined, model.QuarantineValue{
					SourcePath: sourceField.Path,
					Value:      value,
					Reason:     "时间字段无法转换，保持原值并阻断",
				})
				continue
			}
			mapped = converted
		}
		if targetExists && targetField.Path != "" {
			setPath(fields, targetField.Path, mapped)
		} else {
			setPath(fields, sourceField.TargetPath, mapped)
		}
	}
}

func (a *Analyzer) copyAndValidateTarget(
	payload map[string]any,
	fields map[string]any,
	issues *[]model.Issue,
	quarantined *[]model.QuarantineValue,
) {
	for _, field := range a.contracts.Target.Fields {
		value, exists := getPath(payload, field.Path)
		if !exists {
			continue
		}
		if len(field.Enum) > 0 {
			candidate, ok := enumValue(value)
			if !ok || !enumContains(field.Enum, candidate) {
				addUnknownEnum(issues, quarantined, field.Path, field.Path, value, field.Enum, "目标契约")
				continue
			}
		}
		setPath(fields, field.Path, value)
	}
	a.validateRequiredTargets(fields, issues)
}

func (a *Analyzer) validateTargetEnums(
	fields map[string]any,
	issues *[]model.Issue,
	quarantined *[]model.QuarantineValue,
) {
	for _, field := range a.contracts.Target.Fields {
		if len(field.Enum) == 0 || hasIssueField(*issues, field.Path) {
			continue
		}
		value, exists := getPath(fields, field.Path)
		if !exists {
			continue
		}
		candidate, ok := enumValue(value)
		if !ok || !enumContains(field.Enum, candidate) {
			addUnknownEnum(issues, quarantined, field.Path, field.Path, value, field.Enum, "目标契约")
			deletePath(fields, field.Path)
		}
	}
}

func (a *Analyzer) validateRequiredTargets(fields map[string]any, issues *[]model.Issue) {
	for _, field := range a.contracts.Target.Fields {
		if !field.Required || hasIssueField(*issues, field.Path) {
			continue
		}
		if _, exists := getPath(fields, field.Path); !exists {
			addIssue(issues, model.Issue{
				Code:     "missing_required_field",
				Severity: "high",
				Field:    field.Path,
				Message:  fmt.Sprintf("目标字段 %s 缺失，未写入默认值", field.Path),
				Action:   "quarantine_missing_value",
			})
		}
	}
}

func addUnknownEnum(
	issues *[]model.Issue,
	quarantined *[]model.QuarantineValue,
	sourcePath string,
	targetPath string,
	value any,
	expected []string,
	contractLabel string,
) {
	candidate := valueLabel(value)
	addIssue(issues, model.Issue{
		Code:     "unknown_enum",
		Severity: "high",
		Field:    targetPath,
		Value:    value,
		Message:  fmt.Sprintf("字段 %s 的枚举值 %q 不在%s中", sourcePath, candidate, contractLabel),
		Expected: expected,
		Action:   "quarantine_unknown_enum",
	})
	*quarantined = append(*quarantined, model.QuarantineValue{
		SourcePath: sourcePath,
		Value:      value,
		Reason:     "未知枚举保持原值并阻断，不替换为默认值",
	})
}

func addIssue(issues *[]model.Issue, issue model.Issue) {
	*issues = append(*issues, issue)
}

func hasIssueField(issues []model.Issue, field string) bool {
	for _, issue := range issues {
		if issue.Field == field {
			return true
		}
	}
	return false
}
