package demo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"prefexplain/internal/domain"
	"prefexplain/internal/ranker"
	"prefexplain/internal/service"
)

const displayedDiffLines = 8

func readEnvelope(root, relPath string) (*domain.SnapshotEnvelope, error) {
	raw, err := os.ReadFile(filepath.Join(root, relPath))
	if err != nil {
		return nil, err
	}
	var env domain.SnapshotEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	return &env, nil
}

func runDisablePhase(r *reporter, svc *service.Service, root string) (*domain.ActionReport, error) {
	report, err := svc.Disable("t-demo", "pref-hike", "demo")
	if err != nil {
		return nil, err
	}
	r.printf("[disable] pref-hike 已关闭，记忆版本 v%d；快照写入：%s\n",
		report.MemoryRevision, report.SnapshotPath)

	changed := ranker.ChangedOnly(report.Diff)
	ranker.SortForDisplay(changed)
	r.printf("[diff] before-disable -> after-disable, 触发偏好=pref-hike, 变动候选 %d 个:\n", len(changed))
	for i, entry := range changed {
		if i >= displayedDiffLines {
			break
		}
		attr := "[]"
		if len(entry.Attribution) > 0 {
			attr = "[" + strings.Join(entry.Attribution, ",") + "]"
		}
		r.printf("  %-23s#%d -> #%d (Δ=%+d) 归因=%s\n",
			entry.CandidateID, entry.BeforeRank, entry.AfterRank, entry.Delta, attr)
	}
	if len(changed) > displayedDiffLines {
		r.printf("  ... 其余 %d 个变动略\n", len(changed)-displayedDiffLines)
	}

	snapshotAbs := filepath.Join(root, report.SnapshotPath)
	_, statErr := os.Stat(snapshotAbs)
	r.check("关闭后快照文件存在", statErr == nil, report.SnapshotPath)

	env, envErr := readEnvelope(root, report.SnapshotPath)
	if envErr != nil {
		r.check("关闭快照可解析且不含 pref-hike 因素 ", false, envErr.Error())
	} else {
		noHike := env.Result != nil && !factorReferences(env.Result, "pref-hike")
		r.check("关闭快照不再引用 pref-hike 因素 ", noHike, "")
		healthVersion := env.MemoryVersions["pref-health"]
		r.check("关闭快照保留其余偏好版本", healthVersion == 1,
			fmt.Sprintf("health version=%d", healthVersion))
	}

	trail := report.RevisionTrail
	trailOK := len(trail) == 2 && trail[len(trail)-1].Revision == 2 &&
		trail[len(trail)-1].PreferenceID == "pref-hike" &&
		trail[len(trail)-1].Versions["pref-hike"] == 2
	r.check("记忆版本轨迹追加到 v2", trailOK, fmt.Sprintf("versions=%d", len(trail)))

	return report, nil
}

func runDeletePhase(r *reporter, svc *service.Service, root string) (*domain.ActionReport, error) {
	report, err := svc.Delete("t-demo", "pref-health")
	if err != nil {
		return nil, err
	}

	reasonIDs := make([]string, 0, len(report.InvalidatedReasons))
	for _, reason := range report.InvalidatedReasons {
		reasonIDs = append(reasonIDs, reason.ID)
	}
	r.printf("[delete] pref-health 已删除（v%d），同步失效理由 %d 条：[%s]\n",
		report.PreferenceVersion, len(reasonIDs), strings.Join(reasonIDs, " "))

	expected := []string{
		service.ReasonID("t-demo", "pref-health", "cand-lakeside-walk"),
		service.ReasonID("t-demo", "pref-health", "cand-yoga-studio"),
	}
	reasonsOK := len(report.InvalidatedReasons) == 2 && strings.Join(reasonIDs, ",") == strings.Join(expected, ",")
	r.check("删除同步失效理由", reasonsOK, fmt.Sprintf("count=%d", len(report.InvalidatedReasons)))

	noHealth := !factorReferences(report.After, "pref-health")
	r.check("删除后结果无 pref-health 解释项 ", noHealth, "")
	noHike := !factorReferences(report.After, "pref-hike")
	r.check("删除后结果无 pref-hike 解释项 ", noHike, "")

	r.printf("[snapshot] 删除后快照写入：%s\n", report.SnapshotPath)

	env, envErr := readEnvelope(root, report.SnapshotPath)
	if envErr != nil {
		r.check("删除后快照可解析且无相关解释项 ", false, envErr.Error())
	} else {
		snapshotClean := env.Result != nil &&
			!factorReferences(env.Result, "pref-health") &&
			!factorReferences(env.Result, "pref-hike")
		r.check("删除后快照无相关解释项 ", snapshotClean, "")
	}

	tbPrefs := svc.Preferences("t-b")
	tbIDs := make(map[string]bool)
	for _, pref := range tbPrefs {
		tbIDs[pref.ID] = true
	}
	tbVisible := tbIDs["pref-b-art"] && tbIDs["pref-b-secret"]
	r.check("租户 B 自己仍可见其偏好 ID ", tbVisible, "")

	tbResult, err := svc.Results("t-b")
	if err != nil {
		return nil, err
	}
	tbResultJSON, _ := json.Marshal(tbResult)
	tbPrefsJSON, _ := json.Marshal(tbPrefs)
	tbTokens := svc.PrivacyTokens("t-b")
	tbLeak := firstLeak(string(tbResultJSON)+string(tbPrefsJSON), tbTokens)
	r.check("租户 B 响应不泄露敏感原文 ", tbLeak == "", tbLeak)

	return report, nil
}
