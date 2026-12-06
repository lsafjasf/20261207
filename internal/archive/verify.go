package archive

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"flaky-evidence/internal/model"
)

// Verify recomputes every receipt hash and checks that all attempt files are
// present and byte-identical to the sealed snapshot.
func Verify(root string) (*model.Verification, error) {
	idx, err := LoadIndex(root)
	if err != nil {
		return nil, err
	}
	v := &model.Verification{
		OK:          true,
		ArchiveRoot: root,
		VerifiedAt:  time.Now().UTC(),
		Campaigns:   []model.CampaignVerification{},
	}
	for _, entry := range idx.Campaigns {
		cv := verifyCampaign(root, entry)
		if !cv.OK {
			v.OK = false
		}
		v.Campaigns = append(v.Campaigns, cv)
	}
	v.CheckedCampaigns = len(v.Campaigns)
	return v, nil
}

func verifyCampaign(root string, entry model.IndexEntry) model.CampaignVerification {
	out := model.CampaignVerification{CampaignID: entry.ID}
	receiptPath := ReceiptPath(root, entry.ID)
	var receipt model.Receipt
	if err := readJSON(receiptPath, &receipt); err != nil {
		return out
	}
	receiptRaw, err := os.ReadFile(receiptPath)
	if err != nil {
		return out
	}
	out.ReceiptOK = receipt.Algorithm == "sha256" &&
		receipt.CampaignID == entry.ID &&
		receipt.ReceiptID == "rcp-"+entry.ID
	if entry.ReceiptSHA256 != "" && hashHex(receiptRaw) != entry.ReceiptSHA256 {
		out.ReceiptOK = false
	}
	campaignRaw, err := os.ReadFile(CampaignPath(root, entry.ID))
	if err != nil || int64(len(campaignRaw)) != receipt.CampaignBytes || hashHex(campaignRaw) != receipt.CampaignSHA256 {
		out.ReceiptOK = false
	}
	if entry.CampaignSHA256 != "" && receipt.CampaignSHA256 != entry.CampaignSHA256 {
		out.ReceiptOK = false
	}

	out.AttemptsOK = verifyAttemptFiles(root, entry, receipt)
	out.OK = out.ReceiptOK && out.AttemptsOK
	return out
}

func verifyAttemptFiles(root string, entry model.IndexEntry, receipt model.Receipt) bool {
	if len(receipt.AttemptSHA256) != entry.Runs {
		return false
	}
	attemptsDir := filepath.Join(CampaignDir(root, entry.ID), AttemptsDir)
	entries, err := os.ReadDir(attemptsDir)
	if err != nil {
		return false
	}
	seen := map[string]bool{}
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			return false
		}
		id := strings.TrimSuffix(de.Name(), ".json")
		wantHash, ok := receipt.AttemptSHA256[id]
		if !ok {
			return false
		}
		raw, err := os.ReadFile(filepath.Join(attemptsDir, de.Name()))
		if err != nil || hashHex(raw) != wantHash || int64(len(raw)) != receipt.AttemptBytes[id] {
			return false
		}
		seen[id] = true
	}
	for id := range receipt.AttemptSHA256 {
		if !seen[id] {
			return false
		}
	}
	return true
}
