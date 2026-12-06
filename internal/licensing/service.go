package licensing

import (
	"errors"
	"fmt"
	"time"
)

// Service implements the staged license-change workflow.
type Service struct {
	store *Store
	mock  *RegionMock
	seq   int
}

func NewService(store *Store, mock *RegionMock) *Service {
	return &Service{store: store, mock: mock}
}

func (s *Service) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%06d", prefix, s.seq)
}

var (
	ErrStageOrder      = errors.New("invalid stage transition")
	ErrPendingItems    = errors.New("items still pending review")
	ErrUnresolvedItems = errors.New("items not approved")
)

// RequestChange starts a license change and, before anything else, lists the
// derived content affected by it. The change stays in StageImpactListed.
func (s *Service) RequestChange(assetID, newLicense string) (*ChangeRequest, error) {
	asset, err := s.store.Asset(assetID)
	if err != nil {
		return nil, err
	}
	cr := &ChangeRequest{
		ID:         s.nextID("chg"),
		AssetID:    assetID,
		OldLicense: asset.LicenseID,
		NewLicense: newLicense,
		Stage:      StageImpactListed,
		CreatedAt:  time.Now().UTC(),
	}
	for _, d := range s.store.DerivedForAsset(assetID) {
		item := AffectedItem{
			DerivedID:  d.ID,
			OldPurpose: d.Purpose,
			OldLicense: asset.LicenseID,
			State:      ItemPending,
		}
		// Local mock: surface region restriction conflicts while the derived
		// content keeps its lease, processing status and permissions.
		if s.mock != nil {
			if conflict, ok := s.mock.Conflict(newLicense, d.Region); ok {
				item.State = ItemConflict
				item.Conflict = conflict
			}
		}
		cr.Items = append(cr.Items, item)
	}
	s.store.PutChange(cr)
	_ = s.store.AppendAudit(AuditRecord{
		Action:     "change_requested",
		AssetID:    assetID,
		ChangeID:   cr.ID,
		OldLicense: cr.OldLicense,
		NewLicense: newLicense,
		Detail:     fmt.Sprintf("%d derived item(s) affected", len(cr.Items)),
	})
	return cr, nil
}

// BeginItemReview moves a listed change into per-item review.
func (s *Service) BeginItemReview(changeID string) (*ChangeRequest, error) {
	cr, err := s.store.Change(changeID)
	if err != nil {
		return nil, err
	}
	if cr.Stage != StageImpactListed {
		return nil, ErrStageOrder
	}
	cr.Stage = StageItemReview
	return cr, nil
}

// RequestReplacement files a per-item replacement application.
func (s *Service) RequestReplacement(changeID, derivedID string) (*ChangeRequest, error) {
	cr, err := s.changeInReview(changeID)
	if err != nil {
		return nil, err
	}
	item := findItem(cr, derivedID)
	if item == nil {
		return nil, fmt.Errorf("derived %s: %w", derivedID, ErrNotFound)
	}
	if item.State == ItemApproved {
		return nil, ErrStageOrder
	}
	item.State = ItemReplace
	_ = s.store.AppendAudit(AuditRecord{
		Action:     "replacement_requested",
		AssetID:    cr.AssetID,
		DerivedID:  derivedID,
		ChangeID:   cr.ID,
		OldLicense: item.OldLicense,
		OldPurpose: item.OldPurpose,
	})
	return cr, nil
}

// ApproveItem approves a single item (with or without a replacement request).
func (s *Service) ApproveItem(changeID, derivedID string) (*ChangeRequest, error) {
	cr, err := s.changeInReview(changeID)
	if err != nil {
		return nil, err
	}
	item := findItem(cr, derivedID)
	if item == nil {
		return nil, fmt.Errorf("derived %s: %w", derivedID, ErrNotFound)
	}
	if item.State == ItemConflict {
		return nil, fmt.Errorf("derived %s: region conflict unresolved: %s", derivedID, item.Conflict)
	}
	item.State = ItemApproved
	_ = s.store.AppendAudit(AuditRecord{
		Action:     "item_approved",
		AssetID:    cr.AssetID,
		DerivedID:  derivedID,
		ChangeID:   cr.ID,
		OldLicense: item.OldLicense,
		OldPurpose: item.OldPurpose,
	})
	return cr, nil
}

// ApproveChange completes the staged approval once every item is approved.
func (s *Service) ApproveChange(changeID string) (*ChangeRequest, error) {
	cr, err := s.changeInReview(changeID)
	if err != nil {
		return nil, err
	}
	for _, it := range cr.Items {
		if it.State == ItemPending || it.State == ItemReplace {
			return nil, ErrPendingItems
		}
		if it.State != ItemApproved {
			return nil, ErrUnresolvedItems
		}
	}
	cr.Stage = StageApproved
	_ = s.store.AppendAudit(AuditRecord{
		Action:     "change_approved",
		AssetID:    cr.AssetID,
		ChangeID:   cr.ID,
		OldLicense: cr.OldLicense,
		NewLicense: cr.NewLicense,
	})
	return cr, nil
}

// Finalize applies the new license and generates new versions of the derived
// content. It refuses to run before the change is fully re-approved, so no
// new version exists while approval is outstanding.
func (s *Service) Finalize(changeID string) (*ChangeRequest, error) {
	cr, err := s.store.Change(changeID)
	if err != nil {
		return nil, err
	}
	if cr.Stage != StageApproved {
		return nil, ErrStageOrder
	}
	asset, err := s.store.Asset(cr.AssetID)
	if err != nil {
		return nil, err
	}
	asset.LicenseID = cr.NewLicense
	for _, it := range cr.Items {
		d, err := s.store.Derived(it.DerivedID)
		if err != nil {
			continue
		}
		d.Version++
		d.PendingSince = ""
		_ = s.store.AppendAudit(AuditRecord{
			Action:     "version_generated",
			AssetID:    cr.AssetID,
			DerivedID:  d.ID,
			ChangeID:   cr.ID,
			OldLicense: it.OldLicense,
			NewLicense: cr.NewLicense,
			OldPurpose: it.OldPurpose,
			Detail:     fmt.Sprintf("version %d", d.Version),
		})
	}
	cr.Stage = StageFinalized
	_ = s.store.AppendAudit(AuditRecord{
		Action:     "change_finalized",
		AssetID:    cr.AssetID,
		ChangeID:   cr.ID,
		OldLicense: cr.OldLicense,
		NewLicense: cr.NewLicense,
	})
	return cr, nil
}

// Export records a historical export. The purpose identifier captured at
// export time is kept verbatim, even after later license changes.
func (s *Service) Export(derivedID string) (*ExportRecord, error) {
	d, err := s.store.Derived(derivedID)
	if err != nil {
		return nil, err
	}
	rec := ExportRecord{
		ID:         s.nextID("exp"),
		DerivedID:  d.ID,
		Version:    d.Version,
		PurposeID:  d.Purpose,
		ExportedAt: time.Now().UTC(),
	}
	s.store.AddExport(rec)
	_ = s.store.AppendAudit(AuditRecord{
		Action:    "exported",
		AssetID:   d.AssetID,
		DerivedID: d.ID,
		Detail:    fmt.Sprintf("purposeId=%s version=%d", rec.PurposeID, rec.Version),
	})
	return &rec, nil
}

func (s *Service) changeInReview(changeID string) (*ChangeRequest, error) {
	cr, err := s.store.Change(changeID)
	if err != nil {
		return nil, err
	}
	if cr.Stage != StageItemReview {
		return nil, ErrStageOrder
	}
	return cr, nil
}

func findItem(cr *ChangeRequest, derivedID string) *AffectedItem {
	for i := range cr.Items {
		if cr.Items[i].DerivedID == derivedID {
			return &cr.Items[i]
		}
	}
	return nil
}
