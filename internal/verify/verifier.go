package verify

import (
	"fmt"

	"nlqsql/internal/catalog"
	"nlqsql/internal/model"
)

// Verifier runs the governed checks against the current catalog snapshot.
type Verifier struct {
	store *catalog.Store
}

func New(store *catalog.Store) *Verifier { return &Verifier{store: store} }

// Verify re-runs every check for a query and the caller's roles. It is used
// both at generation time and immediately after permission changes.
func (v *Verifier) Verify(q *model.Query, roles []string) model.Verification {
	c := v.store.Catalog()
	result := model.Verification{
		SchemaVersion: c.SchemaVersion,
		Valid:         true,
		FieldChecks:   []model.FieldCheck{},
		CheckedAt:     model.NowUTC(),
	}

	if q.CatalogHash != v.store.Hash() {
		result.Stale = true
		result.Valid = false
		result.Errors = append(result.Errors,
			"查询所依据的表结构版本已变化，旧查询失效，需要重新生成或重新核验")
	}

	t := c.Table(q.Intent.Table)
	if t == nil {
		result.Valid = false
		result.Errors = append(result.Errors, fmt.Sprintf("表 %q 在当前目录中不存在", q.Intent.Table))
		return result
	}

	roleSet := map[string]bool{}
	for _, r := range roles {
		roleSet[r] = true
	}

	allFields := append([]string(nil), q.Intent.Measures...)
	allFields = append(allFields, q.Intent.Dimensions...)
	if t.TimeCol != "" && q.Intent.Grain != model.GrainTotal {
		allFields = append(allFields, t.TimeCol)
	}

	for _, name := range allFields {
		f := t.Field(name)
		check := model.FieldCheck{
			Field: name, QueryGrain: q.Intent.Grain,
			Roles: []string{}, Reasons: []string{},
		}
		if f == nil {
			check.Permitted, check.GrainOK = false, false
			check.Reasons = append(check.Reasons, "字段在当前表结构中不存在")
			result.Valid = false
			result.Errors = append(result.Errors, fmt.Sprintf("字段 %q 已失效", name))
			result.FieldChecks = append(result.FieldChecks, check)
			continue
		}
		check.Column = f.Column
		check.Kind = f.Kind
		check.MinGrain = f.MinGrain
		check.Roles = append([]string(nil), f.Roles...)

		check.Permitted = hasAnyRole(roleSet, f.Roles)
		if !check.Permitted {
			result.Valid = false
			check.Reasons = append(check.Reasons,
				fmt.Sprintf("缺少字段权限，需要角色: %v", f.Roles))
			result.Errors = append(result.Errors,
				fmt.Sprintf("字段 %s 权限不足（需要 %v）", name, f.Roles))
		}

		if f.Deprecated {
			check.GrainOK = false
			result.Valid = false
			check.Reasons = append(check.Reasons, "字段已被标记废弃")
			result.Errors = append(result.Errors,
				fmt.Sprintf("字段 %s 对应列 %s 已废弃", name, f.Column))
		} else if f.Kind == model.KindMeasure && f.MinGrain != "" {
			check.GrainOK = model.GrainAtLeast(q.Intent.Grain, f.MinGrain)
			if !check.GrainOK {
				result.Valid = false
				check.Reasons = append(check.Reasons, fmt.Sprintf(
					"聚合层级 %s(%s) 粗于指标要求的最低层级 %s(%s)",
					q.Intent.Grain, model.GrainName[q.Intent.Grain],
					f.MinGrain, model.GrainName[f.MinGrain]))
				result.Errors = append(result.Errors, fmt.Sprintf(
					"指标 %s 不允许在 %s 层级聚合，最低要求 %s",
					name, model.GrainName[q.Intent.Grain], model.GrainName[f.MinGrain]))
			} else {
				check.Reasons = append(check.Reasons, "聚合层级满足指标口径要求")
			}
		} else {
			// Dimensions and time columns have no measure grain constraint.
			check.GrainOK = true
			check.Reasons = append(check.Reasons, "维度字段无聚合层级限制")
		}

		if check.Permitted && check.GrainOK {
			check.Reasons = append(check.Reasons, "字段权限校验通过")
		}
		result.FieldChecks = append(result.FieldChecks, check)
	}

	if len(result.Errors) == 0 {
		result.Warnings = append(result.Warnings,
			fmt.Sprintf("共核验 %d 个字段，权限与聚合层级均通过", len(result.FieldChecks)))
	}
	return result
}

func hasAnyRole(have map[string]bool, required []string) bool {
	for _, r := range required {
		if have[r] {
			return true
		}
	}
	return false
}
