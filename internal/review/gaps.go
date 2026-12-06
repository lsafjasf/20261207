package review

import "datasetreview/internal/domain"

// GapRow compares one coverage target against the number of reviewable
// samples currently present for that slice.
type GapRow struct {
	Category          string `json:"category"`
	Source            string `json:"source"`
	AnnotationVersion string `json:"annotationVersion"`
	Target            int    `json:"target"`
	Actual            int    `json:"actual"`
	Gap               int    `json:"gap"`
	Met               bool   `json:"met"`
}

// GapReport is the full coverage answer, grouped by the three dimensions.
type GapReport struct {
	Rows             []GapRow  `json:"rows"`
	UntargetedSlices []GapRow  `json:"untargetedSlices"`
	Totals           GapTotals `json:"totals"`
}

// GapTotals summarizes the dataset-wide counts.
type GapTotals struct {
	ReviewableSamples  int `json:"reviewableSamples"`
	QuarantinedSamples int `json:"quarantinedSamples"`
	UnmetSlices        int `json:"unmetSlices"`
	TotalGap           int `json:"totalGap"`
}

type sliceKey struct {
	category string
	source   string
	version  string
}

// CoverageGaps counts reviewable samples per category/source/annotation
// version and subtracts them from the configured targets. Quarantined images
// are not reviewable and therefore never count toward coverage.
func (svc *Service) CoverageGaps() GapReport {
	samples := svc.store.Samples()
	targets := svc.store.Targets()

	counts := map[sliceKey]int{}
	quarantined := 0
	for _, smp := range samples {
		if smp.Status == domain.StatusQuarantined {
			quarantined++
			continue
		}
		key := sliceKey{smp.Category, smp.Source, smp.AnnotationVersion}
		counts[key]++
	}

	targeted := map[sliceKey]bool{}
	rows := make([]GapRow, 0, len(targets))
	for _, t := range targets {
		key := sliceKey{t.Category, t.Source, t.AnnotationVersion}
		targeted[key] = true
		actual := counts[key]
		gap := t.Target - actual
		if gap < 0 {
			gap = 0
		}
		rows = append(rows, GapRow{
			Category:          t.Category,
			Source:            t.Source,
			AnnotationVersion: t.AnnotationVersion,
			Target:            t.Target,
			Actual:            actual,
			Gap:               gap,
			Met:               actual >= t.Target,
		})
	}

	untargeted := []GapRow{}
	for key, actual := range counts {
		if targeted[key] {
			continue
		}
		untargeted = append(untargeted, GapRow{
			Category:          key.category,
			Source:            key.source,
			AnnotationVersion: key.version,
			Target:            0,
			Actual:            actual,
			Gap:               0,
			Met:               false,
		})
	}

	report := GapReport{Rows: rows, UntargetedSlices: untargeted}
	report.Totals.QuarantinedSamples = quarantined
	for _, smp := range samples {
		if smp.Status != domain.StatusQuarantined {
			report.Totals.ReviewableSamples++
		}
	}
	for _, row := range rows {
		if !row.Met {
			report.Totals.UnmetSlices++
			report.Totals.TotalGap += row.Gap
		}
	}
	return report
}
