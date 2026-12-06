package service

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"sync"
	"time"

	"redaction-gateway/internal/detect"
	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/imaging"
	"redaction-gateway/internal/store"
)

type Redactor func(source image.Image, regions []domain.Region) (*imaging.RedactionResult, error)

type Service struct {
	mu       sync.Mutex
	store    *store.Store
	detector detect.Detector
	redact   Redactor
	model    ModelClient
	now      func() time.Time
	newID    func(prefix string) string
}

type Option func(*Service)

func WithDetector(detector detect.Detector) Option {
	return func(service *Service) { service.detector = detector }
}

func WithRedactor(redactor Redactor) Option {
	return func(service *Service) { service.redact = redactor }
}

func WithModelClient(model ModelClient) Option {
	return func(service *Service) { service.model = model }
}

func WithClock(now func() time.Time) Option {
	return func(service *Service) { service.now = now }
}

func New(dataDir string, options ...Option) (*Service, error) {
	repository, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}
	return NewWithStore(repository, options...), nil
}

func NewWithStore(repository *store.Store, options ...Option) *Service {
	service := &Service{
		store:    repository,
		detector: detect.NewMockDetector(),
		redact:   imaging.RedactToPNG,
		model:    NewMockModelClient(),
		now:      time.Now,
		newID:    newIdentifier,
	}
	for _, option := range options {
		option(service)
	}
	return service
}

func (s *Service) Repository() *store.Store { return s.store }

func newIdentifier(prefix string) string {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return prefix + "-" + time.Now().Format("20060102T150405.000000000")
	}
	return fmt.Sprintf("%s-%d-%s", prefix, time.Now().UnixNano(), hex.EncodeToString(random[:4]))
}

func (s *Service) currentTime() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}

func (s *Service) addSnapshot(caseRecord *domain.Case, action string, actor domain.Actor, note string) {
	snapshot := domain.Snapshot{
		ID:            s.newID("snap"),
		Action:        action,
		Actor:         actor,
		Permissions:   actor.Permissions(),
		Status:        caseRecord.Status,
		PolicyVersion: caseRecord.PolicyVersion,
		Note:          note,
		Regions:       cloneRegions(caseRecord.Regions),
		Redaction:     cloneRedactionState(caseRecord.Redaction),
		CreatedAt:     s.currentTime(),
	}
	caseRecord.History = append(caseRecord.History, snapshot)
	caseRecord.UpdatedAt = s.currentTime()
}

func cloneRegions(source []domain.Region) []domain.Region {
	if source == nil {
		return []domain.Region{}
	}
	return append([]domain.Region(nil), source...)
}

func cloneRedactionState(source *domain.RedactionState) *domain.RedactionState {
	if source == nil {
		return nil
	}
	copied := *source
	if source.Manifest != nil {
		manifest := *source.Manifest
		manifest.Regions = cloneRegions(source.Manifest.Regions)
		copied.Manifest = &manifest
	}
	return &copied
}

func (s *Service) deliverReceipt(receipt domain.Receipt) error {
	if receipt.ID == "" {
		receipt.ID = s.newID("rcpt")
	}
	if receipt.DeliveredAt.IsZero() {
		receipt.DeliveredAt = s.currentTime()
	}
	if len(receipt.OperatorPermissions) == 0 {
		receipt.OperatorPermissions = receipt.Operator.Permissions()
	}
	if err := s.store.AppendReceipt(receipt); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrReceiptDelivery, err)
	}
	return nil
}

func decodeImage(data []byte) (image.Image, string, error) {
	decoded, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	return decoded, format, nil
}
