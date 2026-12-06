package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"notescribe/internal/auth"
	"notescribe/internal/model"
	"notescribe/internal/recognize"
	"notescribe/internal/store"
)

var (
	ErrNotFound         = errors.New("record not found")
	ErrForbidden        = errors.New("forbidden")
	ErrAlreadyConfirmed = errors.New("word already confirmed: annotation cannot overwrite")
	ErrInvalidStage     = errors.New("invalid stage transition")
	ErrInvalidCandidate = errors.New("candidate value not allowed")
)

// Service 编排 JSON 存储、mock 识别与审批规则。
type Service struct {
	store  *store.Store
	engine *recognize.Engine
	now    func() time.Time
}

func New(st *store.Store, eng *recognize.Engine) *Service {
	return &Service{store: st, engine: eng, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%s", prefix, hex.EncodeToString(b))
}

func (s *Service) audit(u auth.User, action, resource string, detail interface{}) error {
	events, err := s.store.LoadAudit()
	if err != nil {
		return err
	}
	events = append(events, model.AuditEvent{
		ID: s.newID("evt"), Actor: u.ID, Role: string(u.Role),
		Action: action, Resource: resource, Detail: detail, CreatedAt: s.now(),
	})
	return s.store.SaveAudit(events)
}

func findPage(pages []model.Page, id string) *model.Page {
	for i := range pages {
		if pages[i].ID == id {
			return &pages[i]
		}
	}
	return nil
}

func pageIndex(pages []model.Page, id string) int {
	for i := range pages {
		if pages[i].ID == id {
			return i
		}
	}
	return -1
}

func findWord(words []model.Word, id string) *model.Word {
	for i := range words {
		if words[i].ID == id {
			return &words[i]
		}
	}
	return nil
}

// AuditEvents 仅供管理员查看 JSON 审计文件内容。
func (s *Service) AuditEvents(u auth.User) ([]model.AuditEvent, error) {
	if !auth.CanAdmin(u) {
		return nil, ErrForbidden
	}
	s.store.RLock()
	defer s.store.RUnlock()
	return s.store.LoadAudit()
}
