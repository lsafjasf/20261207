package policy

import (
	"fmt"
	"time"

	"redaction-gateway/internal/domain"
)

type PurposeConfig struct {
	RequiredKinds []domain.MaskKind `json:"required_kinds"`
	AllowedKinds  []domain.MaskKind `json:"allowed_kinds"`
	Algorithm     string            `json:"algorithm"`
	Padding       int               `json:"padding"`
	MinConfidence float64           `json:"min_confidence"`
}

type Policy struct {
	Version   string                           `json:"version"`
	Name      string                           `json:"name"`
	CreatedAt time.Time                        `json:"created_at"`
	Purposes  map[domain.Purpose]PurposeConfig `json:"purposes"`
}

type Event struct {
	ID             string       `json:"id"`
	At             time.Time    `json:"at"`
	Actor          domain.Actor `json:"actor"`
	Action         string       `json:"action"`
	FromVersion    string       `json:"from_version,omitempty"`
	ToVersion      string       `json:"to_version,omitempty"`
	PreservedCases int          `json:"preserved_cases,omitempty"`
	Note           string       `json:"note,omitempty"`
}

func DefaultPolicies() []Policy {
	createdV1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	createdV2 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	return []Policy{
		{
			Version:   "v1",
			Name:      "baseline boundary policy",
			CreatedAt: createdV1,
			Purposes: map[domain.Purpose]PurposeConfig{
				domain.PurposeModelTraining: {
					RequiredKinds: []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID},
					AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID, domain.KindManualMask},
					Algorithm:     "solid-black-v1",
					Padding:       4,
					MinConfidence: 0.80,
				},
				domain.PurposeModelInference: {
					RequiredKinds: []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID},
					AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID, domain.KindManualMask},
					Algorithm:     "solid-black-v1",
					Padding:       4,
					MinConfidence: 0.80,
				},
				domain.PurposeBoundaryReview: {
					RequiredKinds: []domain.MaskKind{domain.KindInternalID},
					AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID, domain.KindManualMask},
					Algorithm:     "solid-black-v1",
					Padding:       2,
					MinConfidence: 0.70,
				},
			},
		},
		{
			Version:   "v2",
			Name:      "reviewed padded boundary policy",
			CreatedAt: createdV2,
			Purposes: map[domain.Purpose]PurposeConfig{
				domain.PurposeModelTraining: {
					RequiredKinds: []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID},
					AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID, domain.KindManualMask},
					Algorithm:     "solid-black-v1",
					Padding:       8,
					MinConfidence: 0.90,
				},
				domain.PurposeModelInference: {
					RequiredKinds: []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID},
					AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID, domain.KindManualMask},
					Algorithm:     "solid-black-v1",
					Padding:       6,
					MinConfidence: 0.90,
				},
				domain.PurposeBoundaryReview: {
					RequiredKinds: []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID},
					AllowedKinds:  []domain.MaskKind{domain.KindPersonalInfo, domain.KindInternalID, domain.KindManualMask},
					Algorithm:     "solid-black-v1",
					Padding:       4,
					MinConfidence: 0.85,
				},
			},
		},
	}
}

func Find(policies []Policy, version string) (Policy, error) {
	for _, candidate := range policies {
		if candidate.Version == version {
			return candidate, nil
		}
	}
	return Policy{}, fmt.Errorf("%w: policy %q", domain.ErrNotFound, version)
}

func PreviousVersion(policies []Policy, activeVersion string) (string, error) {
	activeIndex := -1
	for index, candidate := range policies {
		if candidate.Version == activeVersion {
			activeIndex = index
			break
		}
	}
	if activeIndex <= 0 {
		return "", fmt.Errorf("%w: no earlier policy snapshot before %q", domain.ErrPolicyRollback, activeVersion)
	}
	return policies[activeIndex-1].Version, nil
}
