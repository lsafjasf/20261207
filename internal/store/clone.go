package store

import (
	"encoding/json"

	"redaction-gateway/internal/domain"
)

func cloneCase(source *domain.Case) *domain.Case {
	if source == nil {
		return nil
	}
	data, err := json.Marshal(source)
	if err != nil {
		copied := *source
		copied.Regions = append([]domain.Region(nil), source.Regions...)
		copied.ModelCalls = append([]domain.ModelCall(nil), source.ModelCalls...)
		copied.OriginalAccesses = append([]domain.OriginalAccess(nil), source.OriginalAccesses...)
		copied.History = append([]domain.Snapshot(nil), source.History...)
		return &copied
	}
	var copied domain.Case
	if err := json.Unmarshal(data, &copied); err != nil {
		copied = *source
	}
	return &copied
}
