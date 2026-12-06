package migrate

import (
	"fmt"
	"strconv"
	"strings"
)

// semVersion 是解析后的语义化版本（只覆盖本任务需要的 x.y.z 与预发布后缀）。
type semVersion struct {
	major      int
	minor      int
	patch      int
	prerelease string
	raw        string
}

// parseSemVersion 解析 "v1.5.0"、"1.5.0-rc.1" 等形式；前导 v 可省略。
func parseSemVersion(raw string) (semVersion, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return semVersion{}, fmt.Errorf("空版本号")
	}
	prerelease := ""
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		prerelease = s[idx+1:]
		if i := strings.Index(prerelease, "+"); i >= 0 {
			prerelease = prerelease[:i]
		}
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return semVersion{}, fmt.Errorf("非法版本号 %q", raw)
	}
	nums := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return semVersion{}, fmt.Errorf("非法版本号 %q: %w", raw, err)
		}
		nums[i] = n
	}
	return semVersion{major: nums[0], minor: nums[1], patch: nums[2], prerelease: prerelease, raw: raw}, nil
}

// compareSem 返回 -1/0/1；带预发布的版本低于同核心的正式版本。
func compareSem(a, b semVersion) int {
	if a.major != b.major {
		return cmpInt(a.major, b.major)
	}
	if a.minor != b.minor {
		return cmpInt(a.minor, b.minor)
	}
	if a.patch != b.patch {
		return cmpInt(a.patch, b.patch)
	}
	switch {
	case a.prerelease == "" && b.prerelease == "":
		return 0
	case a.prerelease == "":
		return 1
	case b.prerelease == "":
		return -1
	default:
		return strings.Compare(a.prerelease, b.prerelease)
	}
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// CheckConstraint 判断 actual 是否满足约束表达式 require。
// 支持：>= <= > < = == != 以及兼容范围 ^x.y.z、~x.y.z；缺省运算符按 = 处理。
func CheckConstraint(require, actual string) (bool, error) {
	op, verText := splitConstraint(require)
	required, err := parseSemVersion(verText)
	if err != nil {
		return false, fmt.Errorf("约束 %q 无法解析: %w", require, err)
	}
	got, err := parseSemVersion(actual)
	if err != nil {
		return false, fmt.Errorf("实际版本 %q 无法解析: %w", actual, err)
	}
	c := compareSem(got, required)
	switch op {
	case ">=":
		return c >= 0, nil
	case "<=":
		return c <= 0, nil
	case ">":
		return c > 0, nil
	case "<":
		return c < 0, nil
	case "=", "==":
		return c == 0 && got.prerelease == required.prerelease, nil
	case "!=":
		return !(c == 0 && got.prerelease == required.prerelease), nil
	case "^":
		// 兼容范围：>= required 且 < 下一个破坏性版本。
		if c < 0 {
			return false, nil
		}
		var upper semVersion
		switch {
		case required.major > 0:
			upper = semVersion{major: required.major + 1}
		case required.minor > 0:
			upper = semVersion{minor: required.minor + 1}
		default:
			upper = semVersion{patch: required.patch + 1}
		}
		return compareSem(got, upper) < 0, nil
	case "~":
		// 近似范围：>= required 且 < 同 minor 的下一版本。
		if c < 0 {
			return false, nil
		}
		upper := semVersion{major: required.major, minor: required.minor + 1}
		return compareSem(got, upper) < 0, nil
	default:
		return false, fmt.Errorf("不支持的约束运算符 %q", op)
	}
}

// splitConstraint 分离运算符与版本文本。
func splitConstraint(expr string) (op, version string) {
	s := strings.TrimSpace(expr)
	prefixes := []string{">=", "<=", "==", "!=", "^", "~", ">", "<", "="}
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return p, strings.TrimSpace(s[len(p):])
		}
	}
	return "=", s
}
