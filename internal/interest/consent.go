package interest

import "fmt"

// ConsentInput carries the explicit user decision. Purpose is required so
// the recorded snapshot always says what the tag may be used for.
type ConsentInput struct {
	Purpose string
	Reason  string
}

func (s *Service) transition(userID, itemID string, target Phase, in ConsentInput) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	it, err := s.ownedItemLocked(itemID, userID)
	if err != nil {
		return Item{}, err
	}
	old := it.Phase
	if !allowTransition(old, target) {
		return Item{}, fmt.Errorf("%w: %s -> %s", ErrPhaseConflict, old, target)
	}

	now := s.clock.Now()
	it.Phase = target
	it.UpdatedAt = now
	if target == PhaseRevoked {
		ts := now
		it.RevokedAt = &ts
		it.Reason = in.Reason
	}

	snap := AuthorizationSnapshot{
		ID:        s.idLocked("snap"),
		ItemID:    it.ID,
		UserID:    it.UserID,
		Tag:       it.Tag,
		Action:    actionName(target),
		OldPhase:  old,
		NewPhase:  target,
		Purpose:   in.Purpose,
		Reason:    in.Reason,
		CreatedAt: now,
	}
	s.journal.Snapshots = append(s.journal.Snapshots, snap)

	if target == PhaseRevoked {
		s.invalidatePersonalizationLocked(it)
	}
	if err := s.persistLocked(); err != nil {
		return Item{}, err
	}
	return *it, nil
}

func actionName(p Phase) string {
	switch p {
	case PhaseAuthorized:
		return "authorize"
	case PhaseEnabled:
		return "enable"
	case PhaseDisabled:
		return "disable"
	case PhaseRevoked:
		return "revoke"
	default:
		return string(p)
	}
}

// Authorize records explicit, item-scoped consent. Inferred or previously
// disabled items may be authorized; revoked items are terminal.
func (s *Service) Authorize(userID, itemID string, in ConsentInput) (Item, error) {
	if in.Purpose == "" {
		return Item{}, fmt.Errorf("purpose is required for authorization")
	}
	return s.transition(userID, itemID, PhaseAuthorized, in)
}

// Enable turns an authorized item on for personalization use.
func (s *Service) Enable(userID, itemID string) (Item, error) {
	return s.transition(userID, itemID, PhaseEnabled, ConsentInput{})
}

// Disable switches an enabled item off without dropping the authorization.
func (s *Service) Disable(userID, itemID, reason string) (Item, error) {
	return s.transition(userID, itemID, PhaseDisabled, ConsentInput{Reason: reason})
}

// Revoke withdraws consent. The tag stops being usable immediately, the
// personalization cache is invalidated and related leases are released.
func (s *Service) Revoke(userID, itemID, reason string) (Item, error) {
	if reason == "" {
		reason = "user-withdrawal"
	}
	return s.transition(userID, itemID, PhaseRevoked, ConsentInput{Reason: reason})
}

// invalidatePersonalizationLocked bumps the cache generation and releases
// every active lease tied to the item. Called while s.mu is held.
func (s *Service) invalidatePersonalizationLocked(it *Item) {
	s.journal.CacheVersion++
	now := s.clock.Now()
	for _, lease := range s.journal.Leases {
		if lease.ItemID == it.ID && !lease.Released {
			lease.Released = true
			lease.ReleaseReason = "authorization-revoked"
			lease.ReleasedAt = &now
		}
	}
}

// Snapshots returns the full consent history for one user. Every entry
// keeps the old phase, so past decisions remain auditable after revocation.
func (s *Service) Snapshots(userID string) []AuthorizationSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AuthorizationSnapshot, 0)
	for _, snap := range s.journal.Snapshots {
		if snap.UserID == userID {
			out = append(out, snap)
		}
	}
	return out
}
