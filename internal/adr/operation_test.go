package adr

import "testing"

func TestSegmentedOperationRetryAndBlocking(t *testing.T) {
	svc := newTestService(t)
	svc.Create(baseCreate("adr-0001"))

	op, err := svc.CreateOperation(CreateOperationInput{
		DecisionID: "adr-0001", OptionID: "o1",
		Steps: []StepSpec{
			{Name: "provision", Kind: "mock"},
			{Name: "flaky migrate", Kind: "mock", Payload: map[string]string{"fail": "true"}},
			{Name: "verify", Kind: "mock"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.RunStep(op.ID, "s2"); err == nil {
		t.Fatal("s2 must be blocked while s1 is pending")
	}
	if _, err := svc.RunStep(op.ID, "s1"); err != nil {
		t.Fatal(err)
	}

	failed, err := svc.RunStep(op.ID, "s2")
	if err != nil {
		t.Fatal(err)
	}
	st := failed.Steps[1]
	if st.Status != StepFailed || st.Attempts != 1 || st.Error == "" {
		t.Fatalf("failed segment must keep failure record: %+v", st)
	}

	// Fix the mock condition and retry the same segment.
	stored := svc.operations[op.ID]
	stored.Steps[1].Payload = map[string]string{}
	retried, err := svc.RunStep(op.ID, "s2")
	if err != nil {
		t.Fatal(err)
	}
	if retried.Steps[1].Status != StepSucceeded || retried.Steps[1].Attempts != 2 {
		t.Fatalf("retry should succeed, got %+v", retried.Steps[1])
	}
	done, err := svc.RunStep(op.ID, "s3")
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != OpSucceeded {
		t.Fatalf("operation should succeed after all segments, got %s", done.Status)
	}
}

func TestCompareAlternatives(t *testing.T) {
	svc := newTestService(t)
	svc.Create(baseCreate("adr-0001"))

	op1, _ := svc.CreateOperation(CreateOperationInput{
		DecisionID: "adr-0001", OptionID: "o1",
		Steps: []StepSpec{{Name: "a", Kind: "mock"}, {Name: "b", Kind: "mock"}},
	})
	op2, _ := svc.CreateOperation(CreateOperationInput{
		DecisionID: "adr-0001", OptionID: "o2",
		Steps: []StepSpec{{Name: "x", Kind: "mock"}},
	})
	svc.RunStep(op1.ID, "s1")
	svc.RunStep(op2.ID, "s1")

	report, err := svc.CompareAlternatives("adr-0001")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Options) != 2 {
		t.Fatalf("want reports for both options, got %d", len(report.Options))
	}
	byOption := map[string]OptionReport{}
	for _, r := range report.Options {
		byOption[r.OptionID] = r
	}
	if byOption["o1"].Succeeded != 1 || byOption["o1"].Pending != 1 {
		t.Fatalf("o1 progress wrong: %+v", byOption["o1"])
	}
	if byOption["o2"].Succeeded != 1 || byOption["o2"].Status != OpSucceeded {
		t.Fatalf("o2 progress wrong: %+v", byOption["o2"])
	}
}
