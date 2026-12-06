package main

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

// ConfirmCell locks one cell so reshoots no longer touch it.
func (svc *Service) ConfirmCell(sessionID string, row, col int) (*Cell, error) {
	sess, err := svc.st.Session(sessionID)
	if err != nil {
		return nil, err
	}
	cell := sess.CellAt(row, col)
	if cell == nil {
		return nil, errCellNotFound
	}
	cell.Status = StatusConfirmed
	cell.UpdatedAt = time.Now().UTC()
	sess.Revision++
	sess.UpdatedAt = cell.UpdatedAt
	if err := svc.st.SaveSession(sess); err != nil {
		return nil, err
	}
	return cell, nil
}

// Reshoot re-photographs the table under a valid lease. Only
// unconfirmed cells are updated; when the camera angle changed, the
// old coordinates of those cells are invalidated and revalidated, and
// the drift range plus processing status and lease are retained.
func (svc *Service) Reshoot(sessionID, leaseToken string, opts CaptureOptions) (*Session, error) {
	sess, err := svc.st.Session(sessionID)
	if err != nil {
		return nil, err
	}
	if err := svc.st.CheckLease(leaseToken, sessionID); err != nil {
		return nil, fmt.Errorf("service: valid lease required for this operation: %w", err)
	}
	seed := opts.Seed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	rng := rand.New(rand.NewSource(seed))
	cam := &MockCamera{Digits: sess.truth}
	if opts.AngleRad == 0 {
		// A reshoot comes from a moved camera: pick an angle that
		// clearly differs from the previous shot.
		for i := 0; i < 10; i++ {
			a := 0.15 + rng.Float64()*0.8
			opts.AngleRad = a
			if math.Abs(a-sess.AngleRad) >= 0.2 {
				break
			}
		}
	}
	sample := cam.Capture(sess.CellPx, opts)
	now := time.Now().UTC()
	runID := newID("run-", 8)
	oldAngle := sess.AngleRad
	angleChanged := math.Abs(sample.Angle-oldAngle) > revalDriftEpsilonRad

	// First pass: measure how far every cell moved in the new shot.
	newQuads := make(map[[2]int][]Point, len(sess.Cells))
	var driftSum, driftMax float64
	for _, cell := range sess.Cells {
		q := sample.CellQuad(cell.Row, cell.Col)
		newQuads[[2]int{cell.Row, cell.Col}] = q
		mean, max := quadDrift(cell.Source, q)
		driftSum += mean
		if max > driftMax {
			driftMax = max
		}
	}
	meanDrift := round2(driftSum / float64(len(sess.Cells)))
	maxDrift := round2(driftMax)

	log := ReshootLog{
		RunID:        runID,
		At:           now,
		OldAngleRad:  oldAngle,
		NewAngleRad:  round2(sample.Angle),
		AngleChanged: angleChanged,
		MeanDriftPx:  meanDrift,
		MaxDriftPx:   maxDrift,
		LeaseToken:   leaseToken,
	}
	for _, cell := range sess.Cells {
		reval := Revalidation{
			RunID:       runID,
			At:          now,
			MeanDriftPx: meanDrift,
			MaxDriftPx:  maxDrift,
			AngleRad:    round2(sample.Angle),
		}
		if cell.Status == StatusConfirmed {
			// Confirmed cells are frozen: old coordinates stay valid.
			reval.OldConfidence, reval.NewConfidence = cell.Confidence, cell.Confidence
			reval.OldDigit, reval.NewDigit = cell.Digit, cell.Digit
			reval.ConfidenceDelta = 0
			reval.Status = RevalSkippedConfirm
			cell.RevalidationHistory = append(cell.RevalidationHistory, reval)
			cell.UpdatedAt = now
			log.CellsSkipped++
			continue
		}
		fresh, err := svc.processCell(sess, sample, cell.Row, cell.Col, runID, now)
		if err != nil {
			return nil, err
		}
		reval.OldConfidence, reval.NewConfidence = cell.Confidence, fresh.Confidence
		reval.OldDigit, reval.NewDigit = cell.Digit, fresh.Digit
		reval.ConfidenceDelta = round2(fresh.Confidence - cell.Confidence)
		reval.Status = RevalRevalidated
		if !angleChanged {
			reval.Status = RevalAngleUnchanged
		}
		// The angle moved: old coordinates are invalid, replace them.
		cell.Digit = fresh.Digit
		cell.Confidence = fresh.Confidence
		cell.Source = newQuads[[2]int{cell.Row, cell.Col}]
		cell.Evidence = append(cell.Evidence, fresh.Evidence...)
		cell.RevalidationHistory = append(cell.RevalidationHistory, reval)
		cell.UpdatedAt = now
		log.CellsRevalidated++
	}
	sess.AngleRad = round2(sample.Angle)
	sess.Table = sample.TableQuad()
	sess.Reshoots = append(sess.Reshoots, log)
	sess.Revision++
	sess.UpdatedAt = now
	if err := svc.st.SaveSession(sess); err != nil {
		return nil, err
	}
	return sess, nil
}
