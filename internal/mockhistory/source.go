package mockhistory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"schemamatrix/internal/model"
)

type Response struct {
	Status     int       `json:"status"`
	Body       []byte    `json:"-"`
	RecordedAt time.Time `json:"recorded_at"`
	SHA256     string    `json:"sha256"`
}

type Source struct {
	responses map[string]Response
}

func New(observations []model.Observation) (*Source, error) {
	source := &Source{responses: make(map[string]Response, len(observations))}
	for _, obs := range observations {
		body, err := json.Marshal(map[string]any{
			"status":           "recorded",
			"request_id":       obs.RequestID,
			"client_id":        obs.ClientID,
			"client_version":   obs.ClientVersion,
			"contract_version": obs.ContractVersion,
			"recorded_at":      obs.CapturedAt.UTC(),
			"source":           "local_mock_history",
		})
		if err != nil {
			return nil, fmt.Errorf("build mock response for %s: %w", obs.RequestID, err)
		}
		sum := sha256.Sum256(body)
		source.responses[obs.RequestID] = Response{
			Status:     200,
			Body:       body,
			RecordedAt: obs.CapturedAt.UTC(),
			SHA256:     hex.EncodeToString(sum[:]),
		}
	}
	return source, nil
}

func (s *Source) Replay(requestID string) (Response, bool) {
	response, ok := s.responses[requestID]
	if !ok {
		return Response{}, false
	}
	response.Body = append([]byte(nil), response.Body...)
	return response, true
}

func (s *Source) Len() int {
	return len(s.responses)
}
