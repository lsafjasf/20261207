package graph

import (
	"fmt"
	"time"

	"whiteboardgraph/internal/extract"
	"whiteboardgraph/internal/models"
)

// MergeReport summarizes what one extraction run changed.
type MergeReport struct {
	Added     []string
	Updated   []string
	Preserved []string
	Warnings  []models.Warning
}

// Merge folds a fresh extraction into the board.
//
// Confirmed nodes and edges are never overwritten: only observation
// history is appended. Pending objects are updated in place. New objects
// enter as pending; objects missing from this run are flagged stale.
// Undeterminable connectors stay pending and keep their run number plus
// diff range for later review.
func Merge(board *models.Board, raw extract.RawExtraction, run *models.Run) MergeReport {
	report := MergeReport{}
	now := run.At

	nodeByRef := map[string]*models.Node{}
	for _, n := range board.Nodes {
		nodeByRef[n.SourceRef] = n
		n.Stale = true
	}

	seenRefs := map[string]bool{}
	for _, rn := range raw.Nodes {
		seenRefs[rn.Ref] = true
		center := models.Point{X: rn.BBox.X + rn.BBox.Width/2, Y: rn.BBox.Y + rn.BBox.Height/2}
		obs := models.Observation{
			RunID:       run.ID,
			Version:     run.Version,
			BBox:        rn.BBox,
			Center:      center,
			TextRegions: []models.TextRegion{rn.Text},
			At:          now,
		}

		existing := nodeByRef[rn.Ref]
		if existing == nil {
			id := fmt.Sprintf("node-%d", len(board.Nodes)+1)
			node := &models.Node{
				ID:           id,
				SourceRef:    rn.Ref,
				Label:        rn.Label,
				Candidates:   rn.Candidates,
				Status:       models.StatusPending,
				Original:     center,
				Position:     center,
				Size:         models.Point{X: rn.BBox.Width, Y: rn.BBox.Height},
				SourceBBox:   bboxPtr(rn.BBox),
				Observations: []models.Observation{obs},
				FirstSeenRun: run.ID,
				LastSeenRun:  run.ID,
			}
			board.Nodes = append(board.Nodes, node)
			nodeByRef[rn.Ref] = node
			report.Added = append(report.Added, id)
			continue
		}

		existing.Stale = false
		existing.LastSeenRun = run.ID
		existing.Observations = append(existing.Observations, obs)
		if existing.Status == models.StatusConfirmed {
			// Protected: re-shooting must not overwrite confirmed nodes.
			report.Preserved = append(report.Preserved, existing.ID)
			continue
		}
		existing.Label = rn.Label
		existing.Candidates = rn.Candidates
		existing.SourceBBox = bboxPtr(rn.BBox)
		existing.Original = center
		if len(existing.Changes) == 0 {
			existing.Position = center
		}
		report.Updated = append(report.Updated, existing.ID)
	}

	for _, n := range board.Nodes {
		if !seenRefs[n.SourceRef] {
			n.Stale = true
		}
	}

	mergeEdges(board, raw, run, now, &report)

	board.Warnings = Validate(board)
	report.Warnings = board.Warnings
	run.Added = report.Added
	run.Updated = report.Updated
	run.Preserved = report.Preserved
	run.Warnings = board.Warnings
	return report
}

func mergeEdges(board *models.Board, raw extract.RawExtraction, run *models.Run, now time.Time, report *MergeReport) {
	edgeByRef := map[string]*models.Edge{}
	for _, e := range board.Edges {
		edgeByRef[e.SourceRef] = e
		e.Stale = true
	}
	nodeIDByRef := map[string]string{}
	for _, n := range board.Nodes {
		nodeIDByRef[n.SourceRef] = n.ID
	}

	for i, re := range raw.Edges {
		existing := edgeByRef[re.Ref]
		diff := &models.DiffRange{
			RunID:       run.ID,
			Version:     run.Version,
			Index:       i,
			TotalInRun:  len(raw.Edges),
			Description: fmt.Sprintf("批次 %s 第 %d/%d 条连线", run.ID, i+1, len(raw.Edges)),
		}

		if existing == nil {
			id := fmt.Sprintf("edge-%d", len(board.Edges)+1)
			edge := &models.Edge{
				ID:                 id,
				SourceRef:          re.Ref,
				From:               endpoint(re.FromRef, re.FromAnchor, nodeIDByRef),
				To:                 endpoint(re.ToRef, re.ToAnchor, nodeIDByRef),
				Label:              re.Label,
				DirectionConfident: re.DirectionConfident,
				Undeterminable:     !re.DirectionConfident,
				Status:             edgeStatus(re.DirectionConfident),
				FirstSeenRun:       run.ID,
				LastSeenRun:        run.ID,
				Diff:               diff,
			}
			board.Edges = append(board.Edges, edge)
			report.Added = append(report.Added, id)
			continue
		}

		existing.Stale = false
		existing.LastSeenRun = run.ID
		existing.Diff = diff
		existing.From = endpoint(re.FromRef, re.FromAnchor, nodeIDByRef)
		existing.To = endpoint(re.ToRef, re.ToAnchor, nodeIDByRef)
		existing.DirectionConfident = re.DirectionConfident
		if existing.Status == models.StatusConfirmed {
			report.Preserved = append(report.Preserved, existing.ID)
			continue
		}
		existing.Undeterminable = !re.DirectionConfident
		existing.Status = edgeStatus(re.DirectionConfident)
		report.Updated = append(report.Updated, existing.ID)
	}
}

func edgeStatus(confident bool) models.Status {
	if confident {
		return models.StatusPending
	}
	// Cannot judge direction: stays pending, retaining run/diff metadata.
	return models.StatusPending
}

func endpoint(ref string, anchor models.BBox, idByRef map[string]string) models.EdgeEndpoint {
	return models.EdgeEndpoint{NodeID: idByRef[ref], AnchorBBox: &anchor}
}

func bboxPtr(b models.BBox) *models.BBox { return &b }
