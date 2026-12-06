package service

import (
	"fmt"
	"sort"
	"time"

	"multimodal-search/internal/mock"
	"multimodal-search/internal/snapshot"
)

// DeleteReceipt acknowledges an asset deletion and records the reference
// maintenance performed on cross-modal associations.
type DeleteReceipt struct {
	DeleteID              string    `json:"delete_id"`
	Sequence              int       `json:"sequence"`
	DeletedAssetID        string    `json:"deleted_asset_id"`
	DeletedModality       string    `json:"deleted_modality"`
	RemovedEvidenceIDs    []string  `json:"removed_evidence_ids"`
	UpdatedAssociationIDs []string  `json:"updated_association_ids"`
	RemovedAssociationIDs []string  `json:"removed_association_ids"`
	RequestedAt           time.Time `json:"requested_at"`
	SnapshotPath          string    `json:"snapshot_path"`
}

// DeleteResult is returned after deleting one asset together with its
// post-maintenance association state.
type DeleteResult struct {
	Receipt               DeleteReceipt     `json:"receipt"`
	RemainingAssociations []AssociationView `json:"remaining_associations"`
}

// ErrAssetNotFound indicates the requested asset does not exist.
var ErrAssetNotFound = fmt.Errorf("asset not found")

// Delete removes an asset and its evidence, then updates every cross-modal
// reference: associations drop dangling evidence and are removed when they no
// longer span at least two modalities.
func (s *Service) Delete(assetID string) (*DeleteResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	asset, ok := s.assets[assetID]
	if !ok {
		return nil, ErrAssetNotFound
	}

	removedEvidence := make([]string, 0, len(asset.Evidence))
	for _, ev := range asset.Evidence {
		removedEvidence = append(removedEvidence, ev.ID)
		delete(s.evidence, ev.ID)
	}
	sort.Strings(removedEvidence)
	delete(s.assets, assetID)
	s.removeAssetFromCorpus(assetID)

	var updatedIDs, removedIDs []string
	for _, asn := range s.associations {
		before := len(asn.EvidenceIDs)
		asn.EvidenceIDs = filterExisting(asn.EvidenceIDs, s.evidence)
		if len(asn.EvidenceIDs) != before {
			updatedIDs = append(updatedIDs, asn.ID)
		}
		if _, alive := s.viewOf(asn); !alive {
			removedIDs = append(removedIDs, asn.ID)
			delete(s.associations, asn.ID)
		}
	}
	sort.Strings(updatedIDs)
	sort.Strings(removedIDs)

	s.sequence++
	requestedAt := s.now()
	deleteID := newID("d")

	result := &DeleteResult{
		Receipt: DeleteReceipt{
			DeleteID:              deleteID,
			Sequence:              s.sequence,
			DeletedAssetID:        assetID,
			DeletedModality:       string(asset.Modality),
			RemovedEvidenceIDs:    removedEvidence,
			UpdatedAssociationIDs: updatedIDs,
			RemovedAssociationIDs: removedIDs,
			RequestedAt:           requestedAt,
		},
	}
	result.RemainingAssociations = s.allAssociationViews()

	path := snapshot.DeletePath(s.snapshotsDir, deleteID, requestedAt)
	result.Receipt.SnapshotPath = path
	if err := snapshot.WriteAtomic(path, result); err != nil {
		return nil, fmt.Errorf("persist delete snapshot: %w", err)
	}
	return result, nil
}

func (s *Service) removeAssetFromCorpus(assetID string) {
	assets := make([]mock.Asset, 0, len(s.corpus.Assets))
	for _, asset := range s.corpus.Assets {
		if asset.ID != assetID {
			assets = append(assets, asset)
		}
	}
	s.corpus.Assets = assets
}

func (s *Service) allAssociationViews() []AssociationView {
	views := make([]AssociationView, 0, len(s.associations))
	for _, asn := range s.associations {
		if view, ok := s.viewOf(asn); ok {
			views = append(views, view)
		}
	}
	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}

func filterExisting(ids []string, evidence map[string]evidenceLocation) []string {
	kept := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := evidence[id]; ok {
			kept = append(kept, id)
		}
	}
	return kept
}
