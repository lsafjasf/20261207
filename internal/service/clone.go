package service

import "memorytrace/internal/domain"

func cloneSource(in *domain.Source) *domain.Source {
	if in == nil {
		return nil
	}
	cp := *in
	if in.DeletedAt != nil {
		t := *in.DeletedAt
		cp.DeletedAt = &t
	}
	return &cp
}

func cloneMemory(in *domain.Memory) *domain.Memory {
	if in == nil {
		return nil
	}
	cp := *in
	cp.Keywords = append([]string(nil), in.Keywords...)
	if in.RevokedAt != nil {
		t := *in.RevokedAt
		cp.RevokedAt = &t
	}
	return &cp
}

func cloneLease(in *domain.Lease) *domain.Lease {
	if in == nil {
		return nil
	}
	cp := *in
	if in.ReleasedAt != nil {
		t := *in.ReleasedAt
		cp.ReleasedAt = &t
	}
	return &cp
}

func cloneReview(in *domain.ReviewEvent) *domain.ReviewEvent {
	if in == nil {
		return nil
	}
	cp := *in
	cp.AutoRejectedSentenceIDs = append([]string(nil), in.AutoRejectedSentenceIDs...)
	return &cp
}

func cloneRun(in *domain.RegenerationRun) *domain.RegenerationRun {
	if in == nil {
		return nil
	}
	cp := *in
	cp.MemoryIDs = append([]string(nil), in.MemoryIDs...)
	return &cp
}

func cloneArchive(in *domain.Archive) *domain.Archive {
	if in == nil {
		return nil
	}
	cp := *in
	cp.Answer = domain.CloneAnswer(in.Answer)
	cp.Dedupe.RemovedSentenceIDs = append([]string(nil), in.Dedupe.RemovedSentenceIDs...)
	cp.Dedupe.RemovedBindings = append([]domain.BindingRef(nil), in.Dedupe.RemovedBindings...)
	if cp.Dedupe.RemovedBindings == nil {
		cp.Dedupe.RemovedBindings = []domain.BindingRef{}
	}
	if cp.Dedupe.RemovedSentenceIDs == nil {
		cp.Dedupe.RemovedSentenceIDs = []string{}
	}
	if cp.Answer.Sentences == nil {
		cp.Answer.Sentences = []domain.Sentence{}
	}
	if cp.Answer.Conflicts == nil {
		cp.Answer.Conflicts = []domain.Conflict{}
	}
	return &cp
}
