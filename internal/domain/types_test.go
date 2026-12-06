package domain_test

import (
	"encoding/json"
	"testing"

	"memoryreview/internal/domain"
)

func TestSourceRefAcceptsStringOrObject(t *testing.T) {
	var fromString domain.SourceRef
	if err := json.Unmarshal([]byte(`"chat"`), &fromString); err != nil {
		t.Fatalf("decode string source: %v", err)
	}
	if fromString.Kind != "chat" {
		t.Fatalf("string source kind = %q", fromString.Kind)
	}

	var fromObject domain.SourceRef
	if err := json.Unmarshal([]byte(`{"kind":"email","ref":"msg-1","excerpt":"quoted"}`), &fromObject); err != nil {
		t.Fatalf("decode object source: %v", err)
	}
	if fromObject.Kind != "email" || fromObject.Ref != "msg-1" || fromObject.Excerpt != "quoted" {
		t.Fatalf("object source = %+v", fromObject)
	}
}

func TestRoutingAliases(t *testing.T) {
	level, err := domain.NormalizeSensitivity("3")
	if err != nil || level != domain.SensitivityHigh {
		t.Fatalf("normalize high: %q, %v", level, err)
	}
	if queue := domain.NormalizeQueue("critical"); queue != domain.QueueHigh {
		t.Fatalf("critical queue alias = %q", queue)
	}
	if queue := domain.QueueForSensitivity(domain.SensitivityLow); queue != domain.QueueLow {
		t.Fatalf("low queue = %q", queue)
	}
}
