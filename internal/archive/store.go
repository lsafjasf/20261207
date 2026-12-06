package archive

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"flaky-evidence/internal/model"
)

var indexMu sync.Mutex

const (
	CampaignFile     = "campaign.json"
	ReceiptFile      = "receipt.json"
	DispositionsFile = "dispositions.json"
	IndexFile        = "index.json"
	AttemptsDir      = "attempts"
)

func CampaignDir(root, campaignID string) string { return filepath.Join(root, campaignID) }
func CampaignPath(root, campaignID string) string {
	return filepath.Join(CampaignDir(root, campaignID), CampaignFile)
}
func ReceiptPath(root, campaignID string) string {
	return filepath.Join(CampaignDir(root, campaignID), ReceiptFile)
}
func DispositionsPath(root, campaignID string) string {
	return filepath.Join(CampaignDir(root, campaignID), DispositionsFile)
}
func AttemptPath(root, campaignID, attemptID string) string {
	return filepath.Join(CampaignDir(root, campaignID), AttemptsDir, attemptID+".json")
}

func writeJSON(path string, v any) ([]byte, error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return raw, nil
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func LoadCampaign(root, campaignID string) (*model.Campaign, error) {
	var c model.Campaign
	if err := readJSON(CampaignPath(root, campaignID), &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func LoadAttempt(root, campaignID string, index int) (*model.Attempt, error) {
	var a model.Attempt
	if err := readJSON(AttemptPath(root, campaignID, model.AttemptID(index)), &a); err != nil {
		return nil, err
	}
	return &a, nil
}

func LoadDispositions(root, campaignID string) ([]model.Disposition, error) {
	var ds []model.Disposition
	err := readJSON(DispositionsPath(root, campaignID), &ds)
	if errors.Is(err, os.ErrNotExist) {
		return []model.Disposition{}, nil
	}
	if err != nil {
		return nil, err
	}
	return ds, nil
}

func SaveDispositions(root, campaignID string, ds []model.Disposition) error {
	if ds == nil {
		ds = []model.Disposition{}
	}
	_, err := writeJSON(DispositionsPath(root, campaignID), ds)
	return err
}

func LoadIndex(root string) (*model.Index, error) {
	var idx model.Index
	err := readJSON(filepath.Join(root, IndexFile), &idx)
	if errors.Is(err, os.ErrNotExist) {
		return &model.Index{Version: 1, Campaigns: []model.IndexEntry{}}, nil
	}
	if err != nil {
		return nil, err
	}
	if idx.Campaigns == nil {
		idx.Campaigns = []model.IndexEntry{}
	}
	if idx.Version == 0 {
		idx.Version = 1
	}
	return &idx, nil
}

func SaveIndex(root string, idx *model.Index) error {
	if idx == nil {
		return fmt.Errorf("nil index")
	}
	idx.Version = 1
	idx.UpdatedAt = time.Now().UTC()
	if idx.Campaigns == nil {
		idx.Campaigns = []model.IndexEntry{}
	}
	_, err := writeJSON(filepath.Join(root, IndexFile), idx)
	return err
}

// CampaignDigest returns the SHA-256 of the sealed campaign document.
func CampaignDigest(root, campaignID string) (string, error) {
	raw, err := os.ReadFile(CampaignPath(root, campaignID))
	if err != nil {
		return "", err
	}
	return hashHex(raw), nil
}

// SetIndexHandlingState overlays a human disposition on the catalogue entry
// without touching the sealed campaign receipt.
func SetIndexHandlingState(root, campaignID, state string) error {
	indexMu.Lock()
	defer indexMu.Unlock()
	idx, err := LoadIndex(root)
	if err != nil {
		return err
	}
	for i := range idx.Campaigns {
		if idx.Campaigns[i].ID == campaignID {
			idx.Campaigns[i].HandlingState = state
			return SaveIndex(root, idx)
		}
	}
	return fmt.Errorf("campaign %s not found in index", campaignID)
}
