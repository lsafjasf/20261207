package service

import (
	"fmt"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/policy"
)

func (s *Service) RollbackPolicy(actor domain.Actor, targetVersion string) (policy.Policy, policy.Policy, *domain.Receipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := actor.Authorize(domain.PermPolicyRollback); err != nil {
		receipt := domain.Receipt{
			Type:                "policy_rollback",
			DeliveredAt:         s.currentTime(),
			Operator:            actor,
			OperatorPermissions: actor.Permissions(),
			Action:              "rollback_policy",
			Decision:            "denied",
			Detail:              err.Error(),
		}
		if deliveryErr := s.deliverReceipt(receipt); deliveryErr != nil {
			return policy.Policy{}, policy.Policy{}, &receipt, deliveryErr
		}
		return policy.Policy{}, policy.Policy{}, &receipt, err
	}

	from, to, err := s.store.RollbackPolicy(targetVersion)
	if err != nil {
		return policy.Policy{}, policy.Policy{}, nil, err
	}
	preservedCases := len(s.store.ListCases())
	now := s.currentTime()
	event := policy.Event{
		ID:             s.newID("evt"),
		At:             now,
		Actor:          actor,
		Action:         "rollback",
		FromVersion:    from.Version,
		ToVersion:      to.Version,
		PreservedCases: preservedCases,
		Note:           "Policy snapshots, case history, processing status and permission records are retained.",
	}
	if err := s.store.AppendPolicyEvent(event); err != nil {
		return from, to, nil, fmt.Errorf("persist policy rollback event: %w", err)
	}
	receipt := domain.Receipt{
		ID:                  s.newID("rcpt"),
		Type:                "policy_rollback",
		DeliveredAt:         now,
		Operator:            actor,
		OperatorPermissions: actor.Permissions(),
		Action:              "rollback_policy",
		Decision:            "applied",
		FromPolicyVersion:   from.Version,
		ToPolicyVersion:     to.Version,
		Detail:              fmt.Sprintf("rolled back active policy; preserved %d case snapshots and blocked-call states", preservedCases),
	}
	if err := s.store.AppendReceipt(receipt); err != nil {
		return from, to, &receipt, fmt.Errorf("%w: %v", domain.ErrReceiptDelivery, err)
	}
	return from, to, &receipt, nil
}

func (s *Service) Policies() []policy.Policy {
	return s.store.Policies()
}

func (s *Service) ActivePolicy() policy.Policy {
	return s.store.ActivePolicy()
}

func (s *Service) PolicyEvents() []policy.Event {
	return s.store.PolicyEvents()
}
