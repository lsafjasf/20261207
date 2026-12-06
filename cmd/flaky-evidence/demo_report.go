package main

import (
	"fmt"
	"path/filepath"
	"time"

	"flaky-evidence/internal/archive"
	"flaky-evidence/internal/engine"
	"flaky-evidence/internal/model"
)

func writeDemoReports(res *demoResult, cv model.CodeVersion) error {
	now := time.Now().UTC()
	if err := ensureDir(res.ReportDir); err != nil {
		return err
	}
	if err := writeJSONFile(filepath.Join(res.ReportDir, "attempt-records.json"), buildAttemptRecords(res, cv, now)); err != nil {
		return fmt.Errorf("write attempt records: %w", err)
	}
	repro, err := buildMinimalReproduction(res, cv, now)
	if err != nil {
		return err
	}
	if err := writeJSONFile(filepath.Join(res.ReportDir, "minimal-reproduction.json"), repro); err != nil {
		return fmt.Errorf("write minimal reproduction: %w", err)
	}
	if err := writeJSONFile(filepath.Join(res.ReportDir, "verification-receipt.json"), buildVerificationReceipt(res, cv, now)); err != nil {
		return fmt.Errorf("write verification receipt: %w", err)
	}
	return nil
}

func buildAttemptRecords(res *demoResult, cv model.CodeVersion, now time.Time) model.AttemptRecordsReport {
	records := make([]model.Attempt, 0, countAttempts(res.Campaigns))
	for _, c := range res.Campaigns {
		records = append(records, c.Attempts...)
	}
	return model.AttemptRecordsReport{
		SchemaVersion: model.SchemaVersion,
		GeneratedAt:   now,
		CodeVersion:   cv,
		Records:       records,
	}
}

func buildMinimalReproduction(res *demoResult, cv model.CodeVersion, now time.Time) (model.MinimalReproductionReport, error) {
	var campaign *model.Campaign
	var failure *model.Attempt
	for _, c := range res.Campaigns {
		if f := engine.MinimalFailure(c); f != nil && f.Repro != nil {
			if c.Verdict == "flaky" {
				campaign, failure = c, f
				break
			}
			if campaign == nil {
				campaign, failure = c, f
			}
		}
	}
	if campaign == nil || failure == nil || failure.Repro == nil {
		return model.MinimalReproductionReport{}, fmt.Errorf("demo produced no failed attempt to reproduce")
	}
	return model.MinimalReproductionReport{
		SchemaVersion:      model.SchemaVersion,
		GeneratedAt:        now,
		CampaignID:         campaign.ID,
		CampaignVerdict:    campaign.Verdict,
		AttemptIndex:       failure.Index,
		ArchiveCampaignDir: campaign.ArchiveDir,
		ReceiptID:          campaign.ReceiptID,
		CodeVersion:        cv,
		Reproduction:       *failure.Repro,
	}, nil
}

func buildVerificationReceipt(res *demoResult, cv model.CodeVersion, now time.Time) model.VerificationReceiptReport {
	summaries := make([]model.CampaignSummary, 0, len(res.Campaigns))
	for _, c := range res.Campaigns {
		ds, _ := archive.LoadDispositions(res.ArchiveRoot, c.ID)
		summaries = append(summaries, model.CampaignSummary{
			ID:            c.ID,
			Verdict:       c.Verdict,
			Status:        c.Status,
			Runs:          len(c.Attempts),
			Passed:        c.Fluctuation.Passed,
			Failed:        c.Fluctuation.Failed,
			CauseCounts:   c.Fluctuation.CauseCounts,
			HandlingState: engine.EffectiveHandlingState(c, ds),
			Dispositions:  len(ds),
			ReceiptID:     c.ReceiptID,
			ArchiveDir:    c.ArchiveDir,
		})
	}
	verification := model.Verification{ArchiveRoot: res.ArchiveRoot, Campaigns: []model.CampaignVerification{}}
	if res.Verification != nil {
		verification = *res.Verification
	}
	return model.VerificationReceiptReport{
		SchemaVersion: model.SchemaVersion,
		GeneratedAt:   now,
		Command:       "flaky-evidence demo",
		ArchiveRoot:   res.ArchiveRoot,
		ReportDir:     res.ReportDir,
		CodeVersion:   cv,
		Verification:  verification,
		Campaigns:     summaries,
	}
}
