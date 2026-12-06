package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"redaction-gateway/internal/policy"
)

func (s *Store) loadPolicies() error {
	data, err := os.ReadFile(s.policiesPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, &s.policyFile); err != nil {
		return fmt.Errorf("parse %s: %w", s.policiesPath, err)
	}
	return nil
}

func (s *Store) Policies() []policy.Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]policy.Policy(nil), s.policyFile.Policies...)
}

func (s *Store) ActivePolicy() policy.Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	current, err := policy.Find(s.policyFile.Policies, s.policyFile.ActiveVersion)
	if err != nil {
		if len(s.policyFile.Policies) > 0 {
			return s.policyFile.Policies[len(s.policyFile.Policies)-1]
		}
		return policy.Policy{}
	}
	return current
}

func (s *Store) GetPolicy(version string) (policy.Policy, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return policy.Find(s.policyFile.Policies, version)
}

func (s *Store) AddPolicy(candidate policy.Policy, activate bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if candidate.Version == "" {
		return fmt.Errorf("policy version is required")
	}
	for index, existing := range s.policyFile.Policies {
		if existing.Version == candidate.Version {
			s.policyFile.Policies[index] = candidate
			if activate {
				s.policyFile.ActiveVersion = candidate.Version
			}
			return s.writePoliciesLocked()
		}
	}
	s.policyFile.Policies = append(s.policyFile.Policies, candidate)
	if activate || s.policyFile.ActiveVersion == "" {
		s.policyFile.ActiveVersion = candidate.Version
	}
	return s.writePoliciesLocked()
}

func (s *Store) RollbackPolicy(targetVersion string) (policy.Policy, policy.Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	from, err := policy.Find(s.policyFile.Policies, s.policyFile.ActiveVersion)
	if err != nil {
		return policy.Policy{}, policy.Policy{}, err
	}
	target := targetVersion
	if target == "" {
		target, err = policy.PreviousVersion(s.policyFile.Policies, s.policyFile.ActiveVersion)
		if err != nil {
			return policy.Policy{}, policy.Policy{}, err
		}
	}
	to, err := policy.Find(s.policyFile.Policies, target)
	if err != nil {
		return policy.Policy{}, policy.Policy{}, err
	}
	s.policyFile.ActiveVersion = to.Version
	if err := s.writePoliciesLocked(); err != nil {
		return policy.Policy{}, policy.Policy{}, err
	}
	return from, to, nil
}

func (s *Store) AppendPolicyEvent(event policy.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.policyFile.Events = append(s.policyFile.Events, event)
	return s.writePoliciesLocked()
}

func (s *Store) PolicyEvents() []policy.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]policy.Event(nil), s.policyFile.Events...)
}

func (s *Store) writePoliciesLocked() error {
	return WriteJSONAtomic(s.policiesPath, s.policyFile)
}

func (s *Store) PolicyPath() string   { return s.policiesPath }
func (s *Store) ReceiptsPath() string { return s.receiptsPath }
func (s *Store) CasesPath() string    { return s.casesPath }
