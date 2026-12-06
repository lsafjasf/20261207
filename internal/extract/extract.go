// Package extract 从转写文本与不确定标注中提取截止时间与负责人候选，
// 所有候选都带置信度，低置信结果只提示、不自动生效。
package extract

import (
	"fmt"
	"strings"
	"time"

	"voicetask/internal/domain"
)

const (
	// 负责人自动指派阈值：低于该值禁止自动指派。
	AssigneeAutoThreshold = 0.8
	// 截止时间自动采纳阈值。
	DeadlineAutoThreshold = 0.75
	// 匹配阈值：低于该值视为没有可信联系人。
	ContactMatchFloor = 0.45
)

type Service struct {
	contacts []domain.Contact
}

func New(contacts []domain.Contact) *Service {
	return &Service{contacts: contacts}
}

func (s *Service) Contacts() []domain.Contact { return s.contacts }

// AddContact 新增联系人；ID 已存在时覆盖。
func (s *Service) AddContact(c domain.Contact) {
	for i, existing := range s.contacts {
		if existing.ID == c.ID {
			s.contacts[i] = c
			return
		}
	}
	s.contacts = append(s.contacts, c)
}

// Extract 对一条原话执行提取，返回候选项（可能为空）。
func (s *Service) Extract(ut domain.Utterance, uncertain []domain.UncertainToken, ref time.Time) []*domain.ExtractedItem {
	uncertainTexts := make(map[string]float64)
	for _, tok := range uncertain {
		uncertainTexts[tok.Text] = tok.Confidence
	}

	var items []*domain.ExtractedItem

	if hit := parseDeadline(ut.Text, ref, uncertainTexts); hit != nil {
		// 截止时间置信度只受命中词自身的不确定性影响，
		// 不被句中无关噪声词拖低；parseDeadline 已应用该下限。
		conf := hit.confidence
		items = append(items, &domain.ExtractedItem{
			ID:           itemID(ut, "deadline"),
			Kind:         domain.KindDeadline,
			SourceText:   hit.raw,
			Speaker:      ut.Speaker,
			Range:        ut.Range,
			Confidence:   round2(conf),
			AutoEligible: round2(conf) >= DeadlineAutoThreshold,
			Status:       domain.ItemPending,
			Value: domain.ItemValue{DueDate: &domain.DueDateValue{
				Date: hit.date.Format("2006-01-02"), RawText: hit.raw, Confidence: round2(conf),
			}},
		})
	}

	if candidates := s.matchAssignees(ut.Text, uncertainTexts); len(candidates) > 0 {
		conf := candidates[0].Confidence
		items = append(items, &domain.ExtractedItem{
			ID:           itemID(ut, "assignee"),
			Kind:         domain.KindAssignee,
			SourceText:   candidates[0].MatchedOn,
			Speaker:      ut.Speaker,
			Range:        ut.Range,
			Confidence:   round2(conf),
			AutoEligible: round2(conf) >= AssigneeAutoThreshold,
			Status:       domain.ItemPending,
			Value:        domain.ItemValue{Assignee: &domain.AssigneeValue{Candidates: candidates}},
		})
	}

	if title := buildTitle(ut.Text); title != "" {
		conf := round2(0.9)
		items = append(items, &domain.ExtractedItem{
			ID:           itemID(ut, "title"),
			Kind:         domain.KindTitle,
			SourceText:   title,
			Speaker:      ut.Speaker,
			Range:        ut.Range,
			Confidence:   conf,
			AutoEligible: true,
			Status:       domain.ItemPending,
			Value:        domain.ItemValue{},
		})
	}

	return items
}

func itemID(ut domain.Utterance, kind string) string {
	return fmt.Sprintf("item-%d-%d-%s", ut.Range.StartMS, ut.Range.EndMS, kind)
}

// buildTitle 去掉语气词与时间/指派措辞后，保留事项原话做标题。
func buildTitle(text string) string {
	cut := strings.IndexAny(text, "，。,.!！?？;；")
	if cut > 0 {
		text = text[:cut]
	}
	text = strings.TrimSpace(strings.TrimPrefix(text, "请"))
	return text
}
