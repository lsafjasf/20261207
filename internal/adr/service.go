package adr

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"adr-service/internal/store"
)

// Summarizer builds option summaries. The default implementation is a local mock.
type Summarizer interface {
	Summarize(opt Option) string
}

type Service struct {
	mu         sync.Mutex
	store      *store.Store
	decisions  map[string]*Decision
	batches    map[string]*Batch
	operations map[string]*Operation
	seq        int
	summarizer Summarizer
}

func NewService(st *store.Store, summ Summarizer) (*Service, error) {
	s := &Service{
		store:      st,
		decisions:  map[string]*Decision{},
		batches:    map[string]*Batch{},
		operations: map[string]*Operation{},
		summarizer: summ,
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) load() error {
	var list []*Decision
	if err := s.store.Load(store.DecisionsFile, &list); err != nil {
		return fmt.Errorf("load decisions: %w", err)
	}
	for _, d := range list {
		s.decisions[d.ID] = d
		s.seq = max(s.seq, idSuffix(d.ID))
	}

	var bList []*Batch
	if err := s.store.Load(store.BatchesFile, &bList); err != nil {
		return fmt.Errorf("load batches: %w", err)
	}
	for _, b := range bList {
		s.batches[b.ID] = b
		s.seq = max(s.seq, idSuffix(b.ID))
	}

	var oList []*Operation
	if err := s.store.Load(store.OperationsFile, &oList); err != nil {
		return fmt.Errorf("load operations: %w", err)
	}
	for _, op := range oList {
		s.operations[op.ID] = op
		s.seq = max(s.seq, idSuffix(op.ID))
	}
	return nil
}

func (s *Service) persistDecisions() error {
	list := make([]*Decision, 0, len(s.decisions))
	for _, d := range s.decisions {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return s.store.Save(store.DecisionsFile, list)
}

func (s *Service) persistBatches() error {
	list := make([]*Batch, 0, len(s.batches))
	for _, b := range s.batches {
		list = append(list, b)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return s.store.Save(store.BatchesFile, list)
}

func (s *Service) persistOperations() error {
	list := make([]*Operation, 0, len(s.operations))
	for _, op := range s.operations {
		list = append(list, op)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return s.store.Save(store.OperationsFile, list)
}

func (s *Service) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%04d", prefix, s.seq)
}

// idSuffix recovers the monotonic counter from an ID like "batch-0007".
func idSuffix(id string) int {
	parts := strings.Split(id, "-")
	n, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return 0
	}
	return n
}
