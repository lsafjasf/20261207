package model

import "testing"

func TestClassifyMatch(t *testing.T) {
	cases := []struct {
		name      string
		query     string
		candidate string
		kind      MatchKind
		matched   bool
	}{
		{"exact", "Lighthouse ", "lighthouse", MatchExact, true},
		{"singular plural", "ocean", "oceans", MatchSimilar, true},
		{"one edit", "fery", "ferry", MatchSimilar, true},
		{"too distant", "mountain", "ocean", "", false},
		{"empty query", "", "ocean", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kind, matched := ClassifyMatch(tc.query, tc.candidate)
			if matched != tc.matched || kind != tc.kind {
				t.Fatalf("ClassifyMatch(%q,%q) = %q,%v; want %q,%v",
					tc.query, tc.candidate, kind, matched, tc.kind, tc.matched)
			}
		})
	}
}

func TestDistance(t *testing.T) {
	if got := Distance("ocean", "oceans"); got != 1 {
		t.Fatalf("Distance = %d, want 1", got)
	}
	if got := Distance("lighthouse", "lighthouse"); got != 0 {
		t.Fatalf("Distance = %d, want 0", got)
	}
}

func TestCoordinateValidate(t *testing.T) {
	if err := (Coordinate{Kind: CoordTemporal, StartMS: 100, EndMS: 200}).Validate(ModalityAudio); err != nil {
		t.Fatalf("temporal audio coordinate: %v", err)
	}
	if err := (Coordinate{Kind: CoordSpatial, X: 1, Y: 2, Width: 3, Height: 4}).Validate(ModalityImage); err != nil {
		t.Fatalf("spatial image coordinate: %v", err)
	}
	if err := (Coordinate{Kind: CoordDocument, Page: 1, StartOffset: 0, EndOffset: 9}).Validate(ModalityDocument); err != nil {
		t.Fatalf("document coordinate: %v", err)
	}

	mismatched := []struct {
		modality Modality
		coord    Coordinate
	}{
		{ModalityAudio, Coordinate{Kind: CoordSpatial}},
		{ModalityImage, Coordinate{Kind: CoordTemporal, StartMS: 1, EndMS: 0}},
		{ModalityDocument, Coordinate{Kind: CoordDocument, Page: 0}},
		{ModalityImage, Coordinate{Kind: CoordSpatial, Width: -1}},
		{ModalityAudio, Coordinate{Kind: CoordTemporal, StartMS: 9, EndMS: 8}},
	}
	for i, tc := range mismatched {
		if err := tc.coord.Validate(tc.modality); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}
