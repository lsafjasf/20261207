package unknown

import (
	"testing"

	"sdkdep/internal/model"
)

func TestDecodeCapturesUnknownAndKeepsKnown(t *testing.T) {
	data := []byte(`[
		{
			"sampleId": "s-1",
			"projectId": "svc-x",
			"sdkVersion": "std-1.24.0",
			"goVersion": "1.24",
			"callVolume": 12,
			"observedAt": "2026-11-20T08:00:00Z",
			"regionHint": "cn-east-1",
			"canaryTier": "stable"
		}
	]`)

	var samples []model.VersionSample
	hits, err := Decode(data, &samples)
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if len(samples) != 1 || samples[0].SampleID != "s-1" {
		t.Fatalf("known fields not decoded: %+v", samples)
	}

	paths := map[string]bool{}
	for _, hit := range hits {
		paths[hit.FieldPath] = true
	}
	if !paths["[0].regionHint"] || !paths["[0].canaryTier"] {
		t.Fatalf("unknown fields missing, got %v", paths)
	}
	if len(hits) != 2 {
		t.Fatalf("expected 2 unknown hits, got %d", len(hits))
	}
}

func TestDecodeNoUnknownFields(t *testing.T) {
	data := []byte(`{
		"sampleId": "s-2",
		"projectId": "svc-y",
		"sdkVersion": "std-1.24.0",
		"goVersion": "1.24",
		"callVolume": 0,
		"observedAt": "2026-11-20T08:00:00Z"
	}`)

	var sample model.VersionSample
	hits, err := Decode(data, &sample)
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("expected no unknown hits, got %v", hits)
	}
}
