package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

func validateDraft(store *Store, draft *Draft, recording *Recording) *Validation {
	validation := &Validation{
		CheckedAt: nowString(),
		Version:   draft.Version,
		Checks:    []Check{},
	}
	ok := true
	add := func(key, label, status, detail string) {
		validation.Checks = append(validation.Checks, Check{Key: key, Label: label, Status: status, Detail: detail})
		if status == "fail" {
			ok = false
		}
	}

	archivedVersion, err := maxArchivedVersion(store, recording.ID)
	if err != nil {
		add("version", "说明版本", "fail", "无法读取历史归档版本")
	} else if draft.Version > archivedVersion {
		add("version", "说明版本", "pass", fmt.Sprintf("当前 v%d，历史快照最高 v%d", draft.Version, archivedVersion))
	} else {
		add("version", "说明版本", "fail", fmt.Sprintf("当前 v%d 未高于历史快照 v%d", draft.Version, archivedVersion))
	}

	if len(draft.Steps) == 0 {
		add("steps", "步骤数量", "fail", "至少需要保留一个步骤")
	} else {
		add("steps", "步骤数量", "pass", fmt.Sprintf("共 %d 个步骤", len(draft.Steps)))
	}

	timelineProblems := checkTimeline(draft.Steps, recording.DurationMS)
	if len(timelineProblems) == 0 {
		add("timestamps", "时间戳", "pass", fmt.Sprintf("全部步骤位于录屏 0–%s 内，起点顺序正确", formatMS(recording.DurationMS)))
	} else {
		add("timestamps", "时间戳", "fail", strings.Join(timelineProblems, "；"))
	}

	pointerProblems := checkPointerEvidence(draft.Steps)
	if len(pointerProblems) == 0 {
		add("pointer", "鼠标轨迹", "pass", "每个交互步骤均可回放到目标区域内的点击轨迹")
	} else {
		add("pointer", "鼠标轨迹", "fail", strings.Join(pointerProblems, "；"))
	}

	screenshotProblems := checkScreenshots(store, draft.Steps)
	if len(screenshotProblems) == 0 {
		add("screenshots", "步骤截图", "pass", "全部截图均已落盘，敏感区域已遮挡")
	} else {
		add("screenshots", "步骤截图", "fail", strings.Join(screenshotProblems, "；"))
	}

	duplicateKeys := duplicateActionKeys(draft.Steps)
	if len(duplicateKeys) == 0 {
		add("dedupe", "重复步骤", "pass", "未发现重复动作；窗口移动未产生新步骤")
	} else {
		add("dedupe", "重复步骤", "fail", "仍存在重复动作："+strings.Join(duplicateKeys, "、"))
	}

	pending := 0
	for _, step := range draft.Steps {
		if !step.Reviewed {
			pending++
		}
	}
	if pending == 0 {
		add("review", "分步审批", "pass", "全部步骤已逐项确认")
	} else {
		add("review", "分步审批", "fail", fmt.Sprintf("仍有 %d 个步骤待确认", pending))
	}

	missingOCR := 0
	for _, step := range draft.Steps {
		if strings.TrimSpace(step.OCRText) == "" {
			missingOCR++
		}
	}
	if missingOCR == 0 {
		add("ocr", "识别文本", "pass", "本地 mock OCR 已为每个步骤提供文本")
	} else {
		add("ocr", "识别文本", "warn", fmt.Sprintf("%d 个步骤缺少识别文本", missingOCR))
	}

	validation.OK = ok
	return validation
}

func checkTimeline(steps []Step, durationMS int64) []string {
	var problems []string
	previousEnd := int64(-1)
	for i, step := range steps {
		prefix := fmt.Sprintf("步骤 %d", i+1)
		if step.StartMS < 0 || step.EndMS > durationMS {
			problems = append(problems, fmt.Sprintf("%s超出录屏范围", prefix))
		}
		if step.StartMS > step.EndMS {
			problems = append(problems, fmt.Sprintf("%s起点晚于终点", prefix))
		}
		if i > 0 && step.StartMS < previousEnd {
			problems = append(problems, fmt.Sprintf("%s与上一步时间重叠", prefix))
		}
		for _, at := range step.ActionTimesMS {
			if at < step.StartMS || at > step.EndMS {
				problems = append(problems, fmt.Sprintf("%s的点击时间 %s 不在时间范围内", prefix, formatMS(at)))
			}
		}
		previousEnd = step.EndMS
	}
	if len(steps) > 1 {
		ordered := append([]Step(nil), steps...)
		sort.SliceStable(ordered, func(i, j int) bool {
			return ordered[i].StartMS < ordered[j].StartMS
		})
		for i := range steps {
			if steps[i].ID != ordered[i].ID {
				problems = append(problems, "步骤顺序与时间戳顺序不一致")
				break
			}
		}
	}
	return problems
}

func checkPointerEvidence(steps []Step) []string {
	var problems []string
	for i, step := range steps {
		if step.Target == nil {
			continue
		}
		prefix := fmt.Sprintf("步骤 %d「%s」", i+1, step.Title)
		if len(step.PointerEvidence) == 0 {
			problems = append(problems, prefix+"缺少鼠标轨迹")
			continue
		}
		matching := 0
		for _, evidence := range step.PointerEvidence {
			if pointInRegion(evidence.X, evidence.Y, *step.Target, 24) {
				matching++
			}
		}
		if matching == 0 {
			problems = append(problems, prefix+"的鼠标轨迹未命中目标区域")
		}
		if len(step.ActionTimesMS) > 0 && matching < len(step.ActionTimesMS) {
			problems = append(problems, fmt.Sprintf("%s的 %d 次点击只有 %d 次可回放", prefix, len(step.ActionTimesMS), matching))
		}
	}
	return problems
}

func pointInRegion(x, y int, region Region, padding int) bool {
	return x >= region.X-padding && x <= region.X+region.W+padding &&
		y >= region.Y-padding && y <= region.Y+region.H+padding
}

func checkScreenshots(store *Store, steps []Step) []string {
	var problems []string
	for i, step := range steps {
		prefix := fmt.Sprintf("步骤 %d", i+1)
		if step.Screenshot.AssetID == "" {
			problems = append(problems, prefix+"缺少截图")
			continue
		}
		path, _, err := store.AssetPath(step.Screenshot.AssetID)
		if err != nil {
			problems = append(problems, prefix+"截图文件不存在")
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() == 0 {
			problems = append(problems, prefix+"截图文件为空")
		}
		if len(step.MaskedRegions) > 0 && !step.Screenshot.Masked {
			problems = append(problems, prefix+"包含敏感区域但未标记遮挡")
		}
	}
	return problems
}

func duplicateActionKeys(steps []Step) []string {
	seen := make(map[string]bool)
	var duplicates []string
	for _, step := range steps {
		if seen[step.ActionKey] {
			duplicates = append(duplicates, step.Title)
		}
		seen[step.ActionKey] = true
	}
	return duplicates
}

func maxArchivedVersion(store *Store, recordingID string) (int, error) {
	maximum := 0
	err := store.View(func(state *State) error {
		for _, archive := range state.Archives {
			if archive.RecordingID == recordingID && archive.Version > maximum {
				maximum = archive.Version
			}
		}
		return nil
	})
	return maximum, err
}

func formatMS(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	seconds := ms / 1000
	millis := ms % 1000
	return fmt.Sprintf("%02d:%02d.%03d", seconds/60, seconds%60, millis)
}
