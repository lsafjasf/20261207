// Package review implements the dataset review workflow: gap statistics,
// human arbitration, sensitive marking, audit history and the quarantine
// rule that keeps disputed images out of training.
package review

import (
	"errors"
	"time"

	"datasetreview/internal/domain"
	"datasetreview/internal/duplicates"
	"datasetreview/internal/mockbbox"
	"datasetreview/internal/store"
)

// Sentinel errors mapped to HTTP status codes at the transport layer.
var (
	ErrNotFound     = errors.New("sample not found")
	ErrNotDisputed  = errors.New("sample is not in disputed state")
	ErrBadDecision  = errors.New("unknown arbitration decision")
	ErrMissingActor = errors.New("arbitrator is required")
)

// Service holds the review use cases.
type Service struct {
	store *store.Store
	bbox  *mockbbox.Provider
}

// New wires the service to its store and local mock provider.
func New(st *store.Store, bbox *mockbbox.Provider) *Service {
	return &Service{store: st, bbox: bbox}
}

// Recluster recomputes duplicate clusters and persists the assignments.
func (svc *Service) Recluster() []duplicates.Cluster {
	samples := svc.store.Samples()
	clusters := duplicates.Assign(samples)
	_ = svc.store.ReplaceSamples(samples)
	return clusters
}

// Clusters returns the current duplicate clusters.
func (svc *Service) Clusters() []duplicates.Cluster {
	return duplicates.Assign(svc.store.Samples())
}

// ReviewableDisputes lists images a human can still arbitrate: only records
// in the disputed state. Quarantined images leave the review queue.
func (svc *Service) ReviewableDisputes() []domain.Sample {
	out := []domain.Sample{}
	for _, smp := range svc.store.Samples() {
		if smp.Status == domain.StatusDisputed {
			out = append(out, smp)
		}
	}
	return out
}

// ListFilter narrows a sample listing. Empty fields are ignored.
type ListFilter struct {
	Category string
	Source   string
	Status   string
}

// List returns samples matching the filter.
func (svc *Service) List(f ListFilter) []domain.Sample {
	out := []domain.Sample{}
	for _, smp := range svc.store.Samples() {
		if f.Category != "" && smp.Category != f.Category {
			continue
		}
		if f.Source != "" && smp.Source != f.Source {
			continue
		}
		if f.Status != "" && smp.Status != f.Status {
			continue
		}
		out = append(out, smp)
	}
	return out
}

// Get returns one sample.
func (svc *Service) Get(id string) (domain.Sample, error) {
	smp, err := svc.store.Get(id)
	if errors.Is(err, store.ErrNotFound) {
		return domain.Sample{}, ErrNotFound
	}
	return smp, err
}

func now() time.Time { return time.Now().UTC() }
