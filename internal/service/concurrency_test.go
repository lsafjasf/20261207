package service_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"memoryreview/internal/domain"
	"memoryreview/internal/service"
)

func TestConcurrentApprovalCreatesOneVersion(t *testing.T) {
	svc := newService(t)
	const candidates = 8
	items := make([]service.ReviewItem, 0, candidates)
	for i := 0; i < candidates; i++ {
		items = append(items, mustSubmit(t, svc, candidate("theme", fmt.Sprintf("candidate %d", i))))
	}

	start := make(chan struct{})
	outcomes := make(chan error, len(items))
	var wait sync.WaitGroup
	for i, item := range items {
		wait.Add(1)
		go func(index int, id string) {
			defer wait.Done()
			<-start
			_, err := svc.Decide(id, service.DecisionInput{
				ReviewerID: fmt.Sprintf("reviewer-%d", index),
				Decision:   domain.DecisionApprove,
				Comment:    fmt.Sprintf("approval %d", index),
			})
			outcomes <- err
		}(i, item.ID)
	}
	close(start)
	wait.Wait()
	close(outcomes)

	successes := 0
	for err := range outcomes {
		if err == nil {
			successes++
			continue
		}
		if !errors.Is(err, service.ErrConflict) {
			t.Fatalf("unexpected concurrent decision error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("expected exactly one successful approval, got %d", successes)
	}
	memories := svc.Memories()
	if len(memories) != 1 || memories[0].Version != 1 {
		t.Fatalf("expected one active version, got %+v", memories)
	}
	if records := svc.ReviewRecords(); len(records) != 1 {
		t.Fatalf("expected one persisted approval, got %+v", records)
	}
	approved := 0
	invalidated := 0
	for _, item := range svc.Reviews("", "") {
		switch item.Status {
		case domain.CandidateApproved:
			approved++
		case domain.CandidateInvalidated:
			invalidated++
		}
	}
	if approved != 1 || invalidated != candidates-1 {
		t.Fatalf("unexpected candidate states: approved=%d invalidated=%d", approved, invalidated)
	}
}

func TestDuplicateConcurrentDecisionWinsOnce(t *testing.T) {
	svc := newService(t)
	item := mustSubmit(t, svc, candidate("theme", "Prefers compact layouts"))

	start := make(chan struct{})
	outcomes := make(chan error, 12)
	var wait sync.WaitGroup
	for i := 0; i < 12; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			_, err := svc.Decide(item.ID, service.DecisionInput{
				ReviewerID: fmt.Sprintf("reviewer-%d", index),
				Decision:   domain.DecisionApprove,
				Comment:    "same candidate",
			})
			outcomes <- err
		}(i)
	}
	close(start)
	wait.Wait()
	close(outcomes)

	successes := 0
	for err := range outcomes {
		if err == nil {
			successes++
		} else if !errors.Is(err, service.ErrConflict) {
			t.Fatalf("unexpected duplicate decision error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("expected one winning decision, got %d", successes)
	}
	if record := svc.ReviewRecords(); len(record) != 1 {
		t.Fatalf("expected one review record, got %+v", record)
	}
	memory, err := svc.Memory("user-1", "theme")
	if err != nil || memory.Version != 1 {
		t.Fatalf("expected one valid memory version, got %+v, %v", memory, err)
	}
}
