package pdfremap

import (
	"errors"
	"os"
	"sync"
)

var (
	ErrNotFound        = errors.New("pdfremap: not found")
	ErrInvalidDecision = errors.New("pdfremap: decision must be approved or rejected")
)

// Service is the versioned application interface. All methods are safe for
// concurrent use; the review queue is mirrored to a JSON file on disk.
type Service struct {
	mu         sync.Mutex
	versions   map[string]map[string]*DocumentVersion // docID -> versionID -> version
	reports    map[string]*MappingReport              // report key from -> to
	reviews    map[string]*ReviewEntry                // reviewID -> entry
	reviewPath string
}

// NewService creates a service whose review queue persists at reviewPath.
func NewService(reviewPath string) *Service {
	service := &Service{
		versions:   map[string]map[string]*DocumentVersion{},
		reports:    map[string]*MappingReport{},
		reviews:    map[string]*ReviewEntry{},
		reviewPath: reviewPath,
	}
	service.loadReviews()
	return service
}

// PutVersion registers an immutable document version.
func (service *Service) PutVersion(version *DocumentVersion) error {
	if version == nil || version.DocID == "" || version.VersionID == "" {
		return errors.New("pdfremap: version requires docId and versionId")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.versions[version.DocID] == nil {
		service.versions[version.DocID] = map[string]*DocumentVersion{}
	}
	service.versions[version.DocID][version.VersionID] = cloneVersion(version)
	return nil
}

// GetVersion returns a defensive copy of one registered version.
func (service *Service) GetVersion(docID, versionID string) (*DocumentVersion, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	version, err := service.lookupVersion(docID, versionID)
	if err != nil {
		return nil, err
	}
	return cloneVersion(version), nil
}

func (service *Service) lookupVersion(docID, versionID string) (*DocumentVersion, error) {
	versions, ok := service.versions[docID]
	if !ok {
		return nil, ErrNotFound
	}
	version, ok := versions[versionID]
	if !ok {
		return nil, ErrNotFound
	}
	return version, nil
}

func (service *Service) reviewDecisions() map[string]string {
	decisions := map[string]string{}
	for reviewID, entry := range service.reviews {
		if entry.Decision != DecisionPending {
			decisions[reviewID] = entry.Decision
		}
	}
	return decisions
}

func (service *Service) ensureDataDir() error {
	if service.reviewPath == "" {
		return nil
	}
	dir := dirOf(service.reviewPath)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}
