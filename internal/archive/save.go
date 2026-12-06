package archive

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"flaky-evidence/internal/model"
)

// SaveCampaign writes the campaign and every attempt, then seals them with a
// SHA-256 receipt and appends a snapshot to the archive index.
func SaveCampaign(root string, c *model.Campaign) (*model.Receipt, error) {
	if c == nil {
		return nil, fmt.Errorf("nil campaign")
	}
	if c.ID == "" {
		return nil, fmt.Errorf("campaign id is required")
	}
	c.ArchiveDir = CampaignDir(root, c.ID)
	c.ReceiptID = "rcp-" + c.ID
	campaignRaw, err := writeJSON(CampaignPath(root, c.ID), c)
	if err != nil {
		return nil, fmt.Errorf("write campaign: %w", err)
	}

	receipt := &model.Receipt{
		Algorithm:      "sha256",
		ReceiptID:      c.ReceiptID,
		CampaignID:     c.ID,
		ArchivePath:    c.ArchiveDir,
		CampaignSHA256: hashHex(campaignRaw),
		CampaignBytes:  int64(len(campaignRaw)),
		AttemptSHA256:  map[string]string{},
		AttemptBytes:   map[string]int64{},
		CreatedAt:      time.Now().UTC(),
	}
	for i := range c.Attempts {
		att := &c.Attempts[i]
		raw, err := writeJSON(AttemptPath(root, c.ID, att.ID), att)
		if err != nil {
			return nil, fmt.Errorf("write attempt %s: %w", att.ID, err)
		}
		receipt.AttemptSHA256[att.ID] = hashHex(raw)
		receipt.AttemptBytes[att.ID] = int64(len(raw))
	}
	receiptRaw, err := writeJSON(ReceiptPath(root, c.ID), receipt)
	if err != nil {
		return nil, fmt.Errorf("write receipt: %w", err)
	}
	if err := upsertIndex(root, c, receipt, receiptRaw); err != nil {
		return nil, err
	}
	return receipt, nil
}

func upsertIndex(root string, c *model.Campaign, receipt *model.Receipt, receiptRaw []byte) error {
	indexMu.Lock()
	defer indexMu.Unlock()
	idx, err := LoadIndex(root)
	if err != nil {
		return fmt.Errorf("load index: %w", err)
	}
	entry := model.IndexEntry{
		ID:              c.ID,
		Target:          c.Target,
		Caller:          c.Caller.Name,
		Status:          c.Status,
		Verdict:         c.Verdict,
		CodeFingerprint: c.CodeVersion.Fingerprint,
		CreatedAt:       c.CreatedAt,
		CompletedAt:     c.CompletedAt,
		Runs:            len(c.Attempts),
		Passed:          c.Fluctuation.Passed,
		Failed:          c.Fluctuation.Failed,
		ArchiveDir:      c.ArchiveDir,
		ReceiptID:       receipt.ReceiptID,
		CampaignSHA256:  receipt.CampaignSHA256,
		ReceiptSHA256:   hashHex(receiptRaw),
		HandlingState:   c.Handling.State,
	}
	replaced := false
	for i := range idx.Campaigns {
		if idx.Campaigns[i].ID == c.ID {
			idx.Campaigns[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		idx.Campaigns = append(idx.Campaigns, entry)
	}
	if err := SaveIndex(root, idx); err != nil {
		return fmt.Errorf("save index: %w", err)
	}
	return nil
}

func hashHex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
