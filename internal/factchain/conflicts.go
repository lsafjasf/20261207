package factchain

import (
	"encoding/json"
	"fmt"
	"strings"

	changenotes "changenotes"
	"changenotes/internal/domain"
	"changenotes/internal/store"
)

// LoadConflictMock reads the deterministic local conflict mock embedded in
// testdata/mock/conflicts.json. No network access is involved.
func LoadConflictMock() (*domain.ConflictMockFile, error) {
	data, err := changenotes.ReadTestData("testdata/mock/conflicts.json")
	if err != nil {
		return nil, fmt.Errorf("read conflict mock: %w", err)
	}
	var mock domain.ConflictMockFile
	if err := json.Unmarshal(data, &mock); err != nil {
		return nil, fmt.Errorf("parse conflict mock: %w", err)
	}
	return &mock, nil
}

func subjectID(subjects []string, kind string) string {
	prefix := kind + ":"
	for _, s := range subjects {
		if strings.HasPrefix(s, prefix) {
			return strings.TrimPrefix(s, prefix)
		}
	}
	return ""
}

func latestDelivery(state *store.State, version string) *domain.Delivery {
	var latest *domain.Delivery
	for _, d := range state.Deliveries {
		if d.ReleaseVersion != version {
			continue
		}
		if latest == nil || d.Revision > latest.Revision {
			latest = d
		}
	}
	return latest
}

func paragraphReferences(state *store.State, version, kind, id string) bool {
	for _, p := range state.Paragraphs {
		if p.ReleaseVersion != version {
			continue
		}
		for _, ref := range p.SourceRefs {
			if ref.Kind == kind && ref.ID == id {
				return true
			}
		}
	}
	return false
}

func reorderAudited(state *store.State, version string) bool {
	for _, e := range state.Events {
		if e.ReleaseVersion == version && e.Action == "paragraphs_reordered" {
			return true
		}
	}
	return false
}

// BuildConflictSummary loads the local mock cases for version and evaluates
// each case against the current store state, attaching a processing status
// and a human-readable resolution.
func BuildConflictSummary(st *store.Store, version string) (*domain.ConflictSummary, error) {
	mock, err := LoadConflictMock()
	if err != nil {
		return nil, err
	}
	st.RLock()
	defer st.RUnlock()
	state := st.State()

	summary := &domain.ConflictSummary{
		Source:         mock.Source,
		ReleaseVersion: version,
		ByType:         map[string]int{},
		ByStatus:       map[string]int{},
		Items:          []domain.ConflictView{},
	}
	latest := latestDelivery(state, version)

	for _, c := range mock.Cases {
		if version != "" && c.ReleaseVersion != version {
			continue
		}
		view := domain.ConflictView{ConflictCase: c}
		switch c.Type {
		case "duplicate_fact":
			merged := false
			if latest != nil {
				for _, item := range latest.Items {
					if item.Key == c.DedupKey && len(item.Origins) >= 2 {
						merged = true
						break
					}
				}
			}
			if merged {
				view.Status = "resolved"
				view.Resolution = "投递去重已按 " + c.DedupKey + " 合并人工摘要与快照，保留全部来源"
			} else {
				view.Status = "open"
				view.Resolution = "同一事实存在人工摘要与已发布快照重复项，等待投递时按键去重"
			}
		case "old_incident_leak":
			oldID := subjectID(c.Subjects, domain.SourceIncident)
			leaked := oldID != "" && paragraphReferences(state, version, domain.SourceIncident, oldID)
			if leaked {
				view.Status = "open"
				view.Resolution = "旧故障 " + oldID + " 被带入 " + version + " 事实链，必须按版本隔离移除"
			} else {
				view.Status = "resolved"
				view.Resolution = "旧故障 " + oldID + " 属于 " + c.OldRelease +
					"，版本过滤后未进入 " + version + " 段落与公告"
			}
		case "status_mismatch":
			incID := subjectID(c.Subjects, domain.SourceIncident)
			recordStatus := ""
			for _, in := range state.Incidents {
				if in.ID == incID {
					recordStatus = in.Status
					break
				}
			}
			view.Status = "flagged"
			view.Resolution = "本地 mock 状态 " + c.MockStatus + " 与故障记录状态 " +
				recordStatus + " 不一致；以故障记录为权威来源并保留冲突标记"
		case "order_conflict":
			if reorderAudited(state, version) {
				view.Status = "resolved"
				view.Resolution = "调序已落库并写入审计，采用最后一次顺序"
			} else {
				view.Status = "open"
				view.Resolution = "等待流程中调整说明顺序并记录审计"
			}
		default:
			view.Status = "open"
			view.Resolution = "已从本地 mock 获得，等待处理"
		}
		summary.Total++
		summary.ByType[c.Type]++
		summary.ByStatus[view.Status]++
		summary.Items = append(summary.Items, view)
	}
	return summary, nil
}
