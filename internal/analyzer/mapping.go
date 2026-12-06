package analyzer

import (
	"fmt"
	"sort"

	"schemamatrix/internal/model"
)

func BuildMappings(contracts model.Contracts) []model.Mapping {
	target := make(map[string]model.Field, len(contracts.Target.Fields))
	for _, field := range contracts.Target.Fields {
		target[field.Path] = field
	}

	ordered := append([]model.Field(nil), contracts.Source.Fields...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Path == ordered[j].Path {
			return ordered[i].TargetPath < ordered[j].TargetPath
		}
		return ordered[i].Path < ordered[j].Path
	})

	mappings := make([]model.Mapping, 0, len(contracts.Source.Fields)+len(contracts.Target.Fields))
	for i, field := range ordered {
		if field.TargetPath == "" {
			continue
		}
		targetField, targetExists := target[field.TargetPath]
		if !targetExists {
			continue
		}
		transform := field.Transform
		if transform == "" {
			transform = "path_rename_or_nest"
		}
		mapping := model.Mapping{
			ID:             fmt.Sprintf("MAP-%s-%s-%03d", shortName(contracts.Source.Name), shortName(contracts.Target.Name), i+1),
			SourceContract: contracts.Source.Name,
			TargetContract: contracts.Target.Name,
			SourcePath:     field.Path,
			TargetPath:     field.TargetPath,
			Transform:      transform,
			Status:         "mapped",
			Required:       field.Required || targetField.Required,
			Detail:         transformDetail(transform),
		}
		if enumMap, ok := contracts.Source.EnumMaps[field.Path]; ok {
			mapping.EnumMap = enumMap
		}
		mappings = append(mappings, mapping)
	}

	mappedTargets := make(map[string]bool, len(mappings))
	for _, mapping := range mappings {
		mappedTargets[mapping.TargetPath] = true
	}
	onlyTarget := make([]model.Field, 0)
	for _, field := range contracts.Target.Fields {
		if !mappedTargets[field.Path] {
			onlyTarget = append(onlyTarget, field)
		}
	}
	sort.SliceStable(onlyTarget, func(i, j int) bool { return onlyTarget[i].Path < onlyTarget[j].Path })
	for i, field := range onlyTarget {
		mappings = append(mappings, model.Mapping{
			ID:             fmt.Sprintf("MAP-%s-%s-T%02d", shortName(contracts.Source.Name), shortName(contracts.Target.Name), i+1),
			SourceContract: contracts.Source.Name,
			TargetContract: contracts.Target.Name,
			SourcePath:     "",
			TargetPath:     field.Path,
			Transform:      "new_contract_field",
			Status:         "new_target_only",
			Required:       false,
			Detail:         "新契约增加的字段；旧请求未提供时按可选字段或外部元数据处理",
		})
	}
	return mappings
}

func shortName(contract string) string {
	switch contract {
	case "event.request.v1":
		return "1.0-2.0"
	case "event.request.v2":
		return "2.0"
	default:
		return contract
	}
}

func transformDetail(transform string) string {
	switch transform {
	case "epoch_millis_to_rfc3339":
		return "将 epoch 毫秒整数转换为 RFC 3339 时间字符串"
	case "enum_remap":
		return "按契约声明的枚举对应表转换旧枚举；未声明值保持为未知枚举"
	case "new_contract_field":
		return "新契约增加的字段；旧请求未提供时按可选字段或外部元数据处理"
	default:
		return "按字段路径和命名规则迁移到新位置"
	}
}
