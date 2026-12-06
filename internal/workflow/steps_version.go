package workflow

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lsafjasf/20261207/internal/service"
	"github.com/lsafjasf/20261207/internal/store"
)

// stepLineHighBaseline 覆盖高清折线图的点位提取与真值核对。
func (sc *scenario) stepLineHighBaseline() {
	v, err := sc.svc.RegisterMock("line-high")
	sc.check("line-high 高清折线图登记", err == nil && v.ID == "cv-monthly-trend-v1", errText(err))
	rep, err := sc.svc.AnalyzeVersion(v.ID)
	if err != nil || rep == nil {
		sc.check("line-high 分析", false, errText(err))
		return
	}
	geometryOK := len(rep.Readings) == 12 && rep.Summary.ConfHigh == 12 && rep.Summary.ReadingsBlocked == 0
	for _, r := range rep.Readings {
		if r.Point == nil || r.Coordinate == nil || r.Estimate == nil || r.Confidence.Score < 0.8 {
			geometryOK = false
		}
	}
	sc.check("line-high 12 个标记点坐标+高置信估算齐备", geometryOK, fmt.Sprintf("summary=%+v", rep.Summary))
	spec, _ := sc.svc.Mock.Get("line-high")
	rows := reconcile(rep, spec, 1.0, v.ID)
	sc.accuracy = append(sc.accuracy, rows...)
	sc.check("line-high 折线读数对照真值误差 ≤ 1.0", len(rows) == 12 && maxAbsError(rows) <= 1.0,
		fmt.Sprintf("rows=%d maxAbsErr=%.2f", len(rows), maxAbsError(rows)))
	cLH, err := sc.svc.CreateInterpretation(service.InterpretationRequest{VersionID: v.ID, Author: "demo-analyst"})
	sc.check("line-high 结论含 12 条精确主张与双系列要点",
		err == nil && len(cLH.Claims) == 12 && strings.Contains(cLH.Text, "ALPHA") && strings.Contains(cLH.Text, "BETA"),
		fmt.Sprintf("err=%v claims=%d", err, len(cLH.Claims)))
}

// stepVersionReplacement 验证截图换版后旧结论失效、旧校准 stale、旧版本拒写。
func (sc *scenario) stepVersionReplacement() {
	newV, invalidated, staleCals, err := sc.svc.ReplaceChart("bar-v2")
	sc.check("换版流程登记 bar-v2 并返回失效对象",
		err == nil && newV.ID == "cv-bar-quarterly-v2" && newV.ChartID == "bar-quarterly" &&
			newV.SHA256 != sc.v1.SHA256 && newV.Status == "active",
		fmt.Sprintf("newID=%s shaDiffer=%v err=%v", newV.ID, newV.SHA256 != sc.v1.SHA256, err))
	sc.v2 = newV

	v1Got, ok := sc.svc.Store.GetVersion(sc.v1.ID)
	sc.check("旧截图版本 v1 状态变为 superseded", ok && v1Got.Status == "superseded", fmt.Sprintf("status=%s ok=%v", v1Got.Status, ok))

	invIDs := map[string]bool{}
	for _, it := range invalidated {
		invIDs[it.ID] = true
		if it.Status != "stale" || it.InvalidatedAt == nil || !strings.Contains(it.StaleReason, "换版") {
			sc.check("旧结论失效记录字段完整", false, fmt.Sprintf("id=%s status=%s", it.ID, it.Status))
		}
	}
	sc.check("v1 解释结论被批量标记 stale", invIDs[sc.c1.ID] && len(invalidated) == 1,
		fmt.Sprintf("invalidated=%d ids=%v", len(invalidated), invIDs))

	c1Got, ok := sc.svc.Store.GetInterpretation(sc.c1.ID)
	sc.check("旧结论 JSON 中状态为 stale 且保留失效原因",
		ok && c1Got.Status == "stale" && c1Got.InvalidatedAt != nil && strings.Contains(c1Got.StaleReason, sc.v2.ID),
		fmt.Sprintf("status=%s reason=%s", c1Got.Status, c1Got.StaleReason))

	staleCalIDs := map[string]bool{}
	for _, c := range staleCals {
		staleCalIDs[c.ID] = true
	}
	goodCalID := "cal-" + sc.v1.ID + "-axis-1"
	sc.check("绑定旧版本的人工轴校准标记 stale", staleCalIDs[goodCalID], fmt.Sprintf("staleCals=%v", staleCalIDs))

	curBefore := sc.svc.Store.CurrentInterpretations("bar-quarterly")
	sc.check("换版后、新结论生成前当前结论列表为空", len(curBefore) == 0, fmt.Sprintf("current=%d", len(curBefore)))

	_, err = sc.svc.CreateInterpretation(service.InterpretationRequest{VersionID: sc.v1.ID, Author: "late-analyst"})
	var conflict *service.ConflictError
	sc.check("在已换版的旧版本上写入结论返回 409 冲突", errors.As(err, &conflict), errText(err))

	r2, err := sc.svc.AnalyzeVersion(newV.ID)
	if err != nil || r2 == nil {
		sc.check("v2 分析", false, errText(err))
		return
	}
	sc.r2 = r2
	v2High := r2.ExtractOK && len(r2.Readings) == 8 && r2.Summary.ConfHigh == 8 &&
		r2.ImageWidth == 1000 && r2.ImageHeight == 640
	sc.check("v2 新截图（1000×640 新布局）8 条读数高置信", v2High,
		fmt.Sprintf("dims=%dx%d summary=%+v", r2.ImageWidth, r2.ImageHeight, r2.Summary))
	spec, _ := sc.svc.Mock.Get("bar-v2")
	rows := reconcile(r2, spec, 1.0, newV.ID)
	sc.accuracy = append(sc.accuracy, rows...)
	sc.check("v2 读数对照新源数据误差 ≤ 1.0", len(rows) == 8 && maxAbsError(rows) <= 1.0,
		fmt.Sprintf("maxAbsErr=%.2f", maxAbsError(rows)))

	c2, err := sc.svc.CreateInterpretation(service.InterpretationRequest{VersionID: newV.ID, Author: "demo-analyst"})
	if err != nil || c2 == nil {
		sc.check("v2 新结论生成", false, errText(err))
		return
	}
	sc.c2 = c2
	curAfter := sc.svc.Store.CurrentInterpretations("bar-quarterly")
	sc.check("当前结论切换为 v2 新结论且仅一条",
		c2.Status == "valid" && c2.VersionID == newV.ID && len(c2.Claims) == 8 &&
			len(curAfter) == 1 && curAfter[0].ID == c2.ID,
		fmt.Sprintf("c2=%s current=%d", c2.ID, len(curAfter)))

	if _, ok := sc.svc.Store.GetReport("rpt-" + sc.v1.ID); !ok {
		sc.check("旧版本分析报告保留在 reports.json", false, "missing old report")
	} else {
		sc.check("旧版本分析报告保留在 reports.json", true, "rpt-"+sc.v1.ID)
	}
	if regions := sc.svc.Store.ListRegions(sc.v1.ID); len(regions) < 20 {
		sc.check("旧版本原图区域保留", false, fmt.Sprintf("regions=%d", len(regions)))
	} else {
		sc.check("旧版本原图区域保留", true, fmt.Sprintf("regions=%d", len(regions)))
	}
}

// stepReloadPersistence 用全新 Store 重载 JSON，验证按版本持久化与失效状态。
func (sc *scenario) stepReloadPersistence() {
	st2, err := store.New(sc.dataDir)
	if err != nil {
		sc.check("JSON 存储可重新加载", false, err.Error())
		return
	}
	versions := st2.ListVersions()
	sc.check("重载后 7 个 mock 规格版本齐备（bar-quarterly 含 v1/v2 两条记录）", len(versions) == 7,
		fmt.Sprintf("versions=%d", len(versions)))

	c1, ok := st2.GetInterpretation(sc.c1.ID)
	sc.check("重载后旧结论仍为 stale", ok && c1.Status == "stale" && c1.VersionID == sc.v1.ID,
		fmt.Sprintf("ok=%v status=%s", ok, c1.Status))
	c2, ok := st2.GetInterpretation(sc.c2.ID)
	sc.check("重载后新结论仍为 valid 且绑定 v2", ok && c2.Status == "valid" && c2.VersionID == sc.v2.ID,
		fmt.Sprintf("ok=%v status=%s", ok, c2.Status))

	cals := st2.ListCalibrations("")
	activeAxis := 0
	corrections := 0
	for _, c := range cals {
		if c.Kind == "axis" && c.Status == "active" {
			activeAxis++
		}
		if c.Kind == "reading_correction" {
			corrections++
		}
	}
	sc.check("重载后校准记录齐备（良好/被拒轴校准 + 读数修正）", len(cals) >= 3 && corrections == 1,
		fmt.Sprintf("calibrations=%d activeAxis=%d corrections=%d", len(cals), activeAxis, corrections))
	sc.check("重载后全部原图区域可读取", len(st2.AllRegions()) >= 120, fmt.Sprintf("regions=%d", len(st2.AllRegions())))

	// 再走一次幂等换版：不应重复失效或报错。
	newV2, inv2, _, err := sc.svc.ReplaceChart("bar-v2")
	sc.check("重复换版幂等（不产生重复失效）", err == nil && newV2.ID == sc.v2.ID && len(inv2) == 0,
		fmt.Sprintf("err=%v invalidated=%d", err, len(inv2)))
}
