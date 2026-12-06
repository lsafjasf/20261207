package service

import (
	"context"
	"fmt"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/store"
)

func (s *Service) InvokeModel(ctx context.Context, caseID, model string, actor domain.Actor) (*domain.Case, *domain.ModelCall, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := actor.Authorize(domain.PermModelInvoke); err != nil {
		return nil, nil, err
	}
	if model == "" {
		model = "local-mock-model-v1"
	}
	caseRecord, err := s.store.GetCase(caseID)
	if err != nil {
		return nil, nil, err
	}

	manifest := successfulManifest(caseRecord)
	if manifest == nil {
		call := s.appendBlockedModelCall(caseRecord, actor, model, "no successful redaction manifest; original image must not enter model")
		s.addSnapshot(caseRecord, "model_call_blocked", actor, call.Reason)
		if err := s.store.SaveCase(caseRecord); err != nil {
			return caseRecord, call, fmt.Errorf("persist blocked model call: %w", err)
		}
		receipt := domain.Receipt{
			Type:          "model_call_blocked",
			CaseID:        caseRecord.ID,
			ImageID:       caseRecord.ImageID,
			Operator:      actor,
			Action:        "invoke_model",
			Decision:      "blocked",
			PolicyVersion: caseRecord.PolicyVersion,
			Detail:        call.Reason,
		}
		if err := s.deliverReceipt(receipt); err != nil {
			return caseRecord, call, err
		}
		return caseRecord, call, fmt.Errorf("%w: case %s is not ready for model", domain.ErrRedactionBlocked, caseID)
	}

	redactedData, err := s.store.ReadFile(manifest.SafePath)
	if err != nil {
		return s.blockModelCall(caseRecord, actor, model, manifest, fmt.Sprintf("redacted artifact missing: %v", err))
	}
	if actual := store.SHA256Hex(redactedData); actual != manifest.SafeSHA256 {
		return s.blockModelCall(caseRecord, actor, model, manifest, "redacted artifact checksum mismatch")
	}

	result, err := s.model.Invoke(ctx, ModelRequest{
		Model:    model,
		ImagePNG: redactedData,
		Manifest: manifest,
	})
	if err != nil {
		return s.blockModelCall(caseRecord, actor, model, manifest, fmt.Sprintf("mock model invocation failed: %v", err))
	}

	now := s.currentTime()
	call := domain.ModelCall{
		ID:             s.newID("call"),
		Model:          model,
		Actor:          actor,
		Permissions:    actor.Permissions(),
		Status:         "succeeded",
		ManifestID:     manifest.ID,
		RedactedSHA256: result.ImageSHA256,
		Response:       result.Summary,
		CreatedAt:      now,
	}
	caseRecord.ModelCalls = append(caseRecord.ModelCalls, call)
	caseRecord.Status = domain.StatusModelCalled
	s.addSnapshot(caseRecord, "model_invoked", actor, result.Summary)
	if err := s.store.SaveCase(caseRecord); err != nil {
		return caseRecord, &call, fmt.Errorf("persist model call: %w", err)
	}
	receipt := domain.Receipt{
		Type:          "model_call_completed",
		CaseID:        caseRecord.ID,
		ImageID:       caseRecord.ImageID,
		Operator:      actor,
		Action:        "invoke_model",
		Decision:      "delivered",
		PolicyVersion: manifest.PolicyVersion,
		Detail:        result.Summary,
		Checksum:      result.ImageSHA256,
	}
	if err := s.deliverReceipt(receipt); err != nil {
		return caseRecord, &call, err
	}
	return caseRecord, &call, nil
}

func successfulManifest(caseRecord *domain.Case) *domain.RedactionManifest {
	if caseRecord.Redaction == nil || !caseRecord.Redaction.Success {
		return nil
	}
	return caseRecord.Redaction.Manifest
}

func (s *Service) appendBlockedModelCall(caseRecord *domain.Case, actor domain.Actor, model, reason string) *domain.ModelCall {
	call := domain.ModelCall{
		ID:          s.newID("call-blocked"),
		Model:       model,
		Actor:       actor,
		Permissions: actor.Permissions(),
		Status:      "blocked",
		Reason:      reason,
		CreatedAt:   s.currentTime(),
	}
	caseRecord.ModelCalls = append(caseRecord.ModelCalls, call)
	return &call
}

func (s *Service) blockModelCall(caseRecord *domain.Case, actor domain.Actor, model string, manifest *domain.RedactionManifest, reason string) (*domain.Case, *domain.ModelCall, error) {
	call := s.appendBlockedModelCall(caseRecord, actor, model, reason)
	if manifest != nil {
		call.ManifestID = manifest.ID
	}
	s.addSnapshot(caseRecord, "model_call_blocked", actor, reason)
	if err := s.store.SaveCase(caseRecord); err != nil {
		return caseRecord, call, fmt.Errorf("persist blocked model call: %w", err)
	}
	receipt := domain.Receipt{
		Type:          "model_call_blocked",
		CaseID:        caseRecord.ID,
		ImageID:       caseRecord.ImageID,
		Operator:      actor,
		Action:        "invoke_model",
		Decision:      "blocked",
		PolicyVersion: caseRecord.PolicyVersion,
		Detail:        reason,
	}
	if err := s.deliverReceipt(receipt); err != nil {
		return caseRecord, call, err
	}
	return caseRecord, call, fmt.Errorf("%w: %s", domain.ErrRedactionBlocked, reason)
}
