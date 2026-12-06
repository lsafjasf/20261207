package plan

import (
	"fmt"
	"sort"
	"strings"

	"nlqsql/internal/model"
)

// BuildSQL renders a readable, editable ANSI-style SQL statement from an
// intent. Columns always carry the table alias so permission and grain
// checks can be traced back to concrete columns.
func BuildSQL(c *model.Catalog, in *model.Intent) (string, error) {
	t := c.Table(in.Table)
	if t == nil {
		return "", fmt.Errorf("无法定位表: %q", in.Table)
	}
	alias := "d"

	var selectCols []string
	var groupCols []string

	if in.Grain != model.GrainTotal && t.TimeCol != "" {
		expr := timeExpr(t.TimeCol, in.Grain, alias)
		selectCols = append(selectCols, fmt.Sprintf("%s AS stat_period", expr))
		groupCols = append(groupCols, expr)
	}

	dims := append([]string(nil), in.Dimensions...)
	sort.Strings(dims)
	for _, name := range dims {
		f := t.Field(name)
		if f == nil {
			continue
		}
		col := fmt.Sprintf("%s.%s", alias, f.Column)
		selectCols = append(selectCols, col)
		groupCols = append(groupCols, col)
	}

	if len(in.Measures) == 0 {
		return "", fmt.Errorf("未识别到任何受治理指标，无法生成聚合 SQL")
	}
	measures := append([]string(nil), in.Measures...)
	sort.Strings(measures)
	for _, name := range measures {
		f := t.Field(name)
		if f == nil {
			continue
		}
		selectCols = append(selectCols,
			fmt.Sprintf("SUM(%s.%s) AS %s", alias, f.Column, f.Name))
	}

	var where []string
	if in.TimeRange != nil && in.TimeRange.Start != "" && t.TimeCol != "" {
		where = append(where, fmt.Sprintf("%s.%s BETWEEN '%s' AND '%s'",
			alias, t.TimeCol, in.TimeRange.Start, in.TimeRange.End))
	}
	for _, phrase := range in.Filters {
		col, val, ok := strings.Cut(phrase, "=")
		if !ok {
			continue
		}
		f := findColumn(t, col)
		if f == "" {
			continue
		}
		where = append(where, fmt.Sprintf("%s.%s = '%s'", alias, f, val))
	}

	var b strings.Builder
	b.WriteString("SELECT\n  ")
	b.WriteString(strings.Join(selectCols, ",\n  "))
	b.WriteString("\nFROM ")
	b.WriteString(t.Name)
	b.WriteString(" ")
	b.WriteString(alias)
	if len(where) > 0 {
		b.WriteString("\nWHERE ")
		b.WriteString(strings.Join(where, "\n  AND "))
	}
	if len(groupCols) > 0 {
		b.WriteString("\nGROUP BY\n  ")
		b.WriteString(strings.Join(groupCols, ",\n  "))
	}
	b.WriteString(";")
	return b.String(), nil
}

func timeExpr(timeCol, grain, alias string) string {
	col := alias + "." + timeCol
	switch grain {
	case model.GrainHour:
		return fmt.Sprintf("DATE_FORMAT(%s, '%%Y-%%m-%%d %%H:00:00')", col)
	case model.GrainMonth:
		return fmt.Sprintf("DATE_FORMAT(%s, '%%Y-%%m')", col)
	default:
		return fmt.Sprintf("DATE(%s)", col)
	}
}

func findColumn(t *model.Table, businessName string) string {
	for _, f := range t.Fields {
		if f.Name == businessName {
			return f.Column
		}
	}
	return ""
}
