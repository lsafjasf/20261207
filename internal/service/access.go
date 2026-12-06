package service

import (
	"fmt"
	"strings"

	"redaction-gateway/internal/domain"
)

func (s *Service) RequestOriginalAccess(caseID string, actor domain.Actor, reason string) (
	*domain.Case, *domain.OriginalAccess, *domain.Receipt, error,
) {
	s.mu.Lock()
	defer s.mu.Unlock()

	caseRecord, err := s.store.GetCase(caseID)
	if err != nil {
		return nil, nil, nil, err
	}
	trimmedReason := strings.TrimSpace(reason)

	if authErr := actor.Authorize(domain.PermOriginalAccess); authErr != nil {
		now := s.currentTime()
		receipt := domain.Receipt{
			ID:                  s.newID("rcpt"),
			Type:                "original_image_access",
			DeliveredAt:         now,
			CaseID:              caseRecord.ID,
			ImageID:             caseRecord.ImageID,
			Operator:            actor,
			OperatorPermissions: actor.Permissions(),
			Action:              "request_original_access",
			RestorationReason:   trimmedReason,
			Decision:            "denied",
			PolicyVersion:       caseRecord.PolicyVersion,
			Detail:              authErr.Error(),
			Checksum:            caseRecord.OriginalSHA256,
		}
		access := domain.OriginalAccess{
			ID:                s.newID("access"),
			CaseID:            caseRecord.ID,
			ImageID:           caseRecord.ImageID,
			Actor:             actor,
			Permissions:       actor.Permissions(),
			RestorationReason: trimmedReason,
			Decision:          "denied",
			ReceiptID:         receipt.ID,
			OriginalSHA256:    caseRecord.OriginalSHA256,
			CreatedAt:         now,
		}
		caseRecord.OriginalAccesses = append(caseRecord.OriginalAccesses, access)
		s.addSnapshot(caseRecord, "original_access_denied", actor, authErr.Error())
		if saveErr := s.store.SaveCase(caseRecord); saveErr != nil {
			return caseRecord, &access, &receipt, fmt.Errorf("persist denied access: %w", saveErr)
		}
		if receiptErr := s.deliverReceipt(receipt); receiptErr != nil {
			return caseRecord, &access, &receipt, receiptErr
		}
		return caseRecord, &access, &receipt, authErr
	}

	if trimmedReason == "" {
		return nil, nil, nil, fmt.Errorf("%w: restoration reason is required for original image access", domain.ErrInvalidRequest)
	}
	if _, err := s.store.ReadFile(caseRecord.OriginalPath); err != nil {
		return nil, nil, nil, fmt.Errorf("original artifact unavailable: %w", err)
	}

	now := s.currentTime()
	receiptID := s.newID("rcpt")
	grantID := s.newID("access")
	access := domain.OriginalAccess{
		ID:                grantID,
		CaseID:            caseRecord.ID,
		ImageID:           caseRecord.ImageID,
		Actor:             actor,
		Permissions:       actor.Permissions(),
		RestorationReason: trimmedReason,
		Decision:          "granted",
		ReceiptID:         receiptID,
		OriginalSHA256:    caseRecord.OriginalSHA256,
		CreatedAt:         now,
	}
	receipt := domain.Receipt{
		ID:                  receiptID,
		Type:                "original_image_access",
		DeliveredAt:         now,
		CaseID:              caseRecord.ID,
		ImageID:             caseRecord.ImageID,
		Operator:            actor,
		OperatorPermissions: access.Permissions,
		Action:              "access_original_image",
		RestorationReason:   trimmedReason,
		Decision:            "granted",
		AccessGrantID:       grantID,
		PolicyVersion:       caseRecord.PolicyVersion,
		Detail:              "original image access approved after permission and restoration reason check",
		Checksum:            caseRecord.OriginalSHA256,
	}
	if err := s.store.AppendReceipt(receipt); err != nil {
		return caseRecord, &access, &receipt, fmt.Errorf("%w: %v", domain.ErrReceiptDelivery, err)
	}

	caseRecord.OriginalAccesses = append(caseRecord.OriginalAccesses, access)
	s.addSnapshot(caseRecord, "original_access_granted", actor,
		fmt.Sprintf("grant=%s receipt=%s reason=%q", grantID, receiptID, trimmedReason))
	if err := s.store.SaveCase(caseRecord); err != nil {
		return caseRecord, &access, &receipt, fmt.Errorf("persist original access grant: %w", err)
	}
	return caseRecord, &access, &receipt, nil
}

func (s *Service) OpenOriginal(caseID, grantID string) (*domain.Case, *domain.OriginalAccess, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	caseRecord, err := s.store.GetCase(caseID)
	if err != nil {
		return nil, nil, nil, err
	}
	accessIndex := -1
	for index := range caseRecord.OriginalAccesses {
		if caseRecord.OriginalAccesses[index].ID == grantID {
			accessIndex = index
			break
		}
	}
	if accessIndex < 0 {
		return nil, nil, nil, fmt.Errorf("%w: original access grant %q", domain.ErrNotFound, grantID)
	}
	access := caseRecord.OriginalAccesses[accessIndex]
	if access.Decision != "granted" {
		return nil, &access, nil, fmt.Errorf("%w: access grant %q was denied", domain.ErrPermissionDenied, grantID)
	}
	originalData, err := s.store.ReadFile(caseRecord.OriginalPath)
	if err != nil {
		return nil, &access, nil, fmt.Errorf("read original image: %w", err)
	}
	downloadedAt := s.currentTime()
	access.LastDownloadedAt = &downloadedAt
	caseRecord.OriginalAccesses[accessIndex] = access
	s.addSnapshot(caseRecord, "original_downloaded", access.Actor, fmt.Sprintf("grant=%s", grantID))
	if err := s.store.SaveCase(caseRecord); err != nil {
		return caseRecord, &access, originalData, fmt.Errorf("persist download timestamp: %w", err)
	}
	return caseRecord, &access, originalData, nil
}
