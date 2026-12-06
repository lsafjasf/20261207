package httpapi

import (
	"speakerdesk/domain"
	"speakerdesk/internal/service"
)

type reassignBody struct {
	SpeakerID    string  `json:"speakerId"`
	LeaseID      string  `json:"leaseId"`
	Holder       string  `json:"holder"`
	CheckpointID string  `json:"checkpointId"`
	Reason       string  `json:"reason"`
	Source       string  `json:"source"`
	Confidence   float64 `json:"confidence"`
}

func buildReassignReq(utteranceID string, b reassignBody) service.ReassignRequest {
	return service.ReassignRequest{
		UtteranceID:  utteranceID,
		SpeakerID:    b.SpeakerID,
		LeaseID:      b.LeaseID,
		Holder:       b.Holder,
		CheckpointID: b.CheckpointID,
		Reason:       b.Reason,
		Source:       domain.CandidateSource(b.Source),
		Confidence:   b.Confidence,
	}
}
