package review

import (
	"strings"

	"datasetreview/internal/domain"
)

// ArbitrationRequest is the human decision submitted for a disputed image.
type ArbitrationRequest struct {
	Arbitrator    string `json:"arbitrator"`
	Decision      string `json:"decision"`
	Reason        string `json:"reason"`
	ResolvedLabel string `json:"resolvedLabel"`
	// UseModelCandidate may only accompany decision=correct. It lets a human
	// explicitly accept the advisory model label; without it ResolvedLabel
	// must be supplied.
	UseModelCandidate bool `json:"useModelCandidate"`
}

// Arbitrate applies a human decision to a disputed sample. Model candidates
// never resolve a dispute by themselves: accepting one is an explicit human
// act. Quarantined samples are removed from every training export, while the
// arbitrator is retained on the record.
func (svc *Service) Arbitrate(sampleID string, req ArbitrationRequest) (domain.Sample, error) {
	req.Arbitrator = strings.TrimSpace(req.Arbitrator)
	if req.Arbitrator == "" {
		return domain.Sample{}, ErrMissingActor
	}

	smp, err := svc.store.Get(sampleID)
	if err != nil {
		return domain.Sample{}, ErrNotFound
	}
	if smp.Status != domain.StatusDisputed {
		return domain.Sample{}, ErrNotDisputed
	}

	record := domain.Arbitration{
		Arbitrator:    req.Arbitrator,
		Decision:      req.Decision,
		Reason:        strings.TrimSpace(req.Reason),
		PreviousLabel: smp.Label,
		At:            now(),
	}

	switch req.Decision {
	case domain.DecisionUphold:
		smp.Status = domain.StatusApproved
	case domain.DecisionCorrect:
		label := strings.TrimSpace(req.ResolvedLabel)
		if req.UseModelCandidate {
			if smp.ModelCandidate == nil {
				return domain.Sample{}, ErrBadDecision
			}
			label = smp.ModelCandidate.Label
		}
		if label == "" {
			return domain.Sample{}, ErrBadDecision
		}
		smp.Label = label
		record.NewLabel = label
		smp.Status = domain.StatusApproved
	case domain.DecisionQuarantine:
		smp.Status = domain.StatusQuarantined
	default:
		return domain.Sample{}, ErrBadDecision
	}

	smp.Arbitrations = append(smp.Arbitrations, record)
	smp.History = append(smp.History, domain.HistoryEvent{
		Kind:   domain.EventArbitrated,
		Actor:  req.Arbitrator,
		Detail: req.Decision,
		At:     record.At,
	})
	smp.UpdatedAt = record.At

	if err := svc.store.Update(smp); err != nil {
		return domain.Sample{}, err
	}
	return smp, nil
}

// MarkSensitive records a sensitivity flag. Sensitive samples stay in the
// dataset and review queue but carry the flag into exports.
func (svc *Service) MarkSensitive(sampleID, actor string, reasons []string) (domain.Sample, error) {
	smp, err := svc.Get(sampleID)
	if err != nil {
		return domain.Sample{}, err
	}
	clean := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		if reason = strings.TrimSpace(reason); reason != "" {
			clean = append(clean, reason)
		}
	}
	smp.Sensitive = true
	smp.SensitiveReasons = clean
	smp.History = append(smp.History, domain.HistoryEvent{
		Kind:   domain.EventSensitive,
		Actor:  strings.TrimSpace(actor),
		Detail: strings.Join(clean, ","),
		At:     now(),
	})
	smp.UpdatedAt = now()
	if err := svc.store.Update(smp); err != nil {
		return domain.Sample{}, err
	}
	return smp, nil
}

// Recategorize moves a sample to a different category, preserving the prior
// category in the audit history.
func (svc *Service) Recategorize(sampleID, actor, category string) (domain.Sample, error) {
	category = strings.TrimSpace(category)
	if category == "" {
		return domain.Sample{}, ErrBadDecision
	}
	smp, err := svc.Get(sampleID)
	if err != nil {
		return domain.Sample{}, err
	}
	previous := smp.Category
	smp.Category = category
	smp.History = append(smp.History, domain.HistoryEvent{
		Kind:   domain.EventRecategorize,
		Actor:  strings.TrimSpace(actor),
		Detail: previous + " -> " + category,
		At:     now(),
	})
	smp.UpdatedAt = now()
	if err := svc.store.Update(smp); err != nil {
		return domain.Sample{}, err
	}
	return smp, nil
}
