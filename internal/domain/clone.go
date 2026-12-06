package domain

func cloneBinding(in Binding) Binding {
	out := in
	out.MatchedKeywords = append([]string(nil), in.MatchedKeywords...)
	return out
}

func CloneSentence(in Sentence) Sentence {
	out := in
	out.Bindings = make([]Binding, len(in.Bindings))
	for i, binding := range in.Bindings {
		out.Bindings[i] = cloneBinding(binding)
	}
	out.Regenerations = append([]string(nil), in.Regenerations...)
	if in.ConfirmedAt != nil {
		t := *in.ConfirmedAt
		out.ConfirmedAt = &t
	}
	if in.RejectedAt != nil {
		t := *in.RejectedAt
		out.RejectedAt = &t
	}
	return out
}

func CloneAnswer(in Answer) Answer {
	out := in
	out.Sentences = make([]Sentence, len(in.Sentences))
	for i, sentence := range in.Sentences {
		out.Sentences[i] = CloneSentence(sentence)
	}
	out.Conflicts = make([]Conflict, len(in.Conflicts))
	for i, conflict := range in.Conflicts {
		out.Conflicts[i] = conflict
		out.Conflicts[i].MemoryIDs = append([]string(nil), conflict.MemoryIDs...)
		out.Conflicts[i].SentenceIDs = append([]string(nil), conflict.SentenceIDs...)
	}
	return out
}
