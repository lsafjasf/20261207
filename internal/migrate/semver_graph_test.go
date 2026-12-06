package migrate

import (
	"strings"
	"testing"
)

func TestCheckConstraint(t *testing.T) {
	cases := []struct {
		name    string
		require string
		actual  string
		want    bool
	}{
		{"ge satisfied", ">= v1.5.0", "v1.5.0", true},
		{"ge higher", ">= v1.5.0", "v1.6.0", true},
		{"ge lower", ">= v1.5.0", "v1.4.9", false},
		{"plain equals default", "v2.0.1", "v2.0.1", true},
		{"eq mismatch", "= v2.0.1", "v2.0.2", false},
		{"gt", "> v1.4.2", "v1.5.0", true},
		{"lt", "< v3.2.0", "v3.1.0", true},
		{"caret minor major", "^1.4.0", "v1.9.9", true},
		{"caret blocks major", "^1.4.0", "v2.0.0", false},
		{"caret zero minor", "^0.2.0", "v0.2.9", true},
		{"caret zero minor blocks", "^0.2.0", "v0.3.0", false},
		{"tilde", "~1.5.0", "v1.5.9", true},
		{"tilde blocks minor", "~1.5.0", "v1.6.0", false},
		{"prerelease lower than release", ">= v1.0.0", "v1.0.0-rc.1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CheckConstraint(tc.require, tc.actual)
			if err != nil {
				t.Fatalf("CheckConstraint(%q,%q) 返回错误: %v", tc.require, tc.actual, err)
			}
			if got != tc.want {
				t.Fatalf("CheckConstraint(%q,%q) = %v, want %v", tc.require, tc.actual, got, tc.want)
			}
		})
	}
}

func TestCheckConstraintBadExpression(t *testing.T) {
	if _, err := CheckConstraint("~~1.0", "v1.0.0"); err == nil {
		t.Fatal("非法约束应返回错误")
	}
	if _, err := CheckConstraint(">= v1.0", "not-a-version"); err == nil {
		t.Fatal("非法实际版本应返回错误")
	}
}

func TestGraphLayersRespectDependencyOrder(t *testing.T) {
	repos := []Repository{
		{ID: "edge/gateway", DependsOn: []string{"auth/token", "pay/ledger"}},
		{ID: "auth/token", DependsOn: []string{"platform/kit"}},
		{ID: "pay/ledger", DependsOn: []string{"platform/kit"}},
		{ID: "platform/kit"},
	}
	g, err := BuildGraph(repos)
	if err != nil {
		t.Fatalf("BuildGraph: %v", err)
	}
	layers := g.Layers()
	if len(layers) != 3 {
		t.Fatalf("层数 = %d, want 3: %v", len(layers), layers)
	}
	if strings.Join(layers[0], ",") != "platform/kit" {
		t.Fatalf("第 0 层应为 platform/kit, got %v", layers[0])
	}
	if strings.Join(layers[1], ",") != "auth/token,pay/ledger" {
		t.Fatalf("第 1 层应为 auth/token,pay/ledger（排序）, got %v", layers[1])
	}
	if strings.Join(layers[2], ",") != "edge/gateway" {
		t.Fatalf("第 2 层应为 edge/gateway, got %v", layers[2])
	}
	if got := g.DirectDependents("platform/kit"); len(got) != 2 || got[0] != "auth/token" || got[1] != "pay/ledger" {
		t.Fatalf("kit 直接受影响仓库 = %v", got)
	}
}

func TestGraphDetectsCycleAndMissingDep(t *testing.T) {
	if _, err := BuildGraph([]Repository{
		{ID: "a", DependsOn: []string{"b"}},
		{ID: "b", DependsOn: []string{"a"}},
	}); err == nil || !strings.Contains(err.Error(), "环") {
		t.Fatalf("循环依赖应报错并提示环, got %v", err)
	}
	if _, err := BuildGraph([]Repository{
		{ID: "a", DependsOn: []string{"ghost"}},
	}); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("缺失依赖应报错, got %v", err)
	}
	if _, err := BuildGraph([]Repository{{ID: "a", DependsOn: []string{"a"}}}); err == nil {
		t.Fatal("自依赖应报错")
	}
}
