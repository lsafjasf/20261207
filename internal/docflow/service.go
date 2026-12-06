package docflow

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// allowedSources is the allow-list of upstream scan repositories.
var allowedSources = map[string]bool{
	"mock://complex-layout": true,
	"scan://batch-2026-12":  true,
}

// roles maps an access token to its capability set.
var roles = map[string]struct {
	Name string
	Perm map[string]bool
}{
	"token-editor": {
		Name: "editor",
		Perm: map[string]bool{"read": true, "write": true, "confirm": true, "reparse": true, "lock": true, "advance": true},
	},
	"token-reviewer": {
		Name: "reviewer",
		Perm: map[string]bool{"read": true, "confirm": true, "advance": true},
	},
	"token-viewer": {
		Name: "viewer",
		Perm: map[string]bool{"read": true},
	},
}

// Service holds the pipeline business rules.
type Service struct {
	store *Store
	now   func() time.Time
}

func NewService(store *Store) *Service {
	return &Service{store: store, now: time.Now}
}

func (s *Service) checkPermission(token, perm string) (string, error) {
	role, ok := roles[token]
	if !ok {
		return "", errForbidden("无效或缺失访问令牌")
	}
	if !role.Perm[perm] {
		return "", errForbidden("角色 " + role.Name + " 缺少权限 " + perm)
	}
	return role.Name, nil
}

func (s *Service) requireDoc(id string) (*Document, error) {
	doc, ok := s.store.Get(id)
	if !ok {
		return nil, errNotFound("文档不存在: " + id)
	}
	return doc, nil
}

// checkSource ensures an X-Source header matches the document's recorded
// upstream source and remains on the allow-list.
func checkSource(header string, doc *Document) error {
	if header == "" {
		return errValidation("缺少 X-Source 请求头")
	}
	if !allowedSources[header] {
		return errForbidden("来源不在允许清单: " + header)
	}
	if header != doc.Source {
		return errForbidden("X-Source 与文档来源不一致")
	}
	return nil
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Create starts a document at the layout stage.
func (s *Service) Create(token, source string) (*Document, error) {
	if _, err := s.checkPermission(token, "write"); err != nil {
		return nil, err
	}
	if !allowedSources[source] {
		return nil, errValidation("来源不在允许清单: " + source)
	}
	id := "doc-" + newID()
	now := s.now()
	doc := &Document{
		ID:              id,
		Source:          source,
		Stage:           StageLayout,
		AnalysisVersion: 1,
		ImageLocation:   "images/" + id + "/original.tif",
		ResultLocation:  "results/" + id + "/result.json",
		Columns:         mockColumns(id),
		Confirmed:       map[string]Confirm{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	doc.History = append(doc.History, Event{At: now, Actor: "editor", Action: "create", Version: 1})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// Advance moves the document one pipeline step forward.
func (s *Service) Advance(token, id, source string) (*Document, error) {
	actor, err := s.checkPermission(token, "advance")
	if err != nil {
		return nil, err
	}
	doc, err := s.requireDoc(id)
	if err != nil {
		return nil, err
	}
	if err := checkSource(source, doc); err != nil {
		return nil, err
	}
	next := map[Stage]Stage{
		StageLayout:  StageExtract,
		StageExtract: StageMerge,
		StageMerge:   StageReview,
		StageReview:  StageLocked,
	}
	target, ok := next[doc.Stage]
	if !ok {
		return nil, errConflict("文档已锁定，不能继续推进")
	}
	doc.Stage = target
	doc.UpdatedAt = s.now()
	doc.History = append(doc.History, Event{At: doc.UpdatedAt, Actor: actor,
		Action: "advance", Detail: string(target), Version: doc.AnalysisVersion})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func (s *Service) Get(token, id string) (*Document, error) {
	if _, err := s.checkPermission(token, "read"); err != nil {
		return nil, err
	}
	return s.requireDoc(id)
}

func (s *Service) List(token string) ([]*Document, error) {
	if _, err := s.checkPermission(token, "read"); err != nil {
		return nil, err
	}
	return s.store.List(), nil
}
