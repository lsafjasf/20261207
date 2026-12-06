package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"math/rand"
	"time"
)

// Service ties the mock camera, rectification, recognition and the
// store together.
type Service struct {
	st *Store
}

func NewService(st *Store) *Service { return &Service{st: st} }

// CreateSessionRequest parametrizes a new table session.
type CreateSessionRequest struct {
	Rows   int `json:"rows"`
	Cols   int `json:"cols"`
	CellPx int `json:"cell_px"`
	CaptureOptions
}

// CreateSession photographs the mock table, rectifies the grid and
// recognizes every cell, keeping original coordinates per cell.
func (svc *Service) CreateSession(req CreateSessionRequest) (*Session, error) {
	if req.Rows <= 0 {
		req.Rows = 3
	}
	if req.Cols <= 0 {
		req.Cols = 4
	}
	if req.CellPx <= 0 {
		req.CellPx = 48
	}
	seed := req.Seed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	rng := rand.New(rand.NewSource(seed))
	cam := NewMockCamera(req.Rows, req.Cols, rng)
	sample := cam.Capture(req.CellPx, req.CaptureOptions)

	now := time.Now().UTC()
	runID := newID("run-", 8)
	sess := &Session{
		ID:        newID("sess-", 8),
		Rows:      req.Rows,
		Cols:      req.Cols,
		CellPx:    req.CellPx,
		AngleRad:  round2(sample.Angle),
		Revision:  1,
		Table:     sample.TableQuad(),
		CreatedAt: now,
		UpdatedAt: now,
		truth:     cam.Digits,
	}
	for r := 0; r < req.Rows; r++ {
		for c := 0; c < req.Cols; c++ {
			cell, err := svc.processCell(sess, sample, r, c, runID, now)
			if err != nil {
				return nil, err
			}
			sess.Cells = append(sess.Cells, cell)
		}
	}
	sess.CellsDetailed = sess.Cells
	svc.st.AddSession(sess)
	if err := svc.st.SaveSession(sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// processCell rectifies and recognizes one cell and stores its
// evidence tile.
func (svc *Service) processCell(sess *Session, sample *Sample, row, col int, runID string, now time.Time) (*Cell, error) {
	tile, invalid := sample.ExtractTile(row, col)
	digit, margin := recognize(tile, sample.CellPx)
	quad := sample.CellQuad(row, col)
	iou := skewIoU(quad, float64(sample.CellPx), float64(sample.CellPx))
	factors := measureFactors(tile, invalid, iou, margin)

	var buf bytes.Buffer
	if err := png.Encode(&buf, tile); err != nil {
		return nil, err
	}
	rel := EvidencePath(runID, row, col)
	if err := svc.st.WriteEvidencePNG(rel, buf.Bytes()); err != nil {
		return nil, err
	}
	ev := Evidence{
		RunID:        runID,
		At:           now,
		ArtifactPath: rel,
		ArtifactB64:  base64.StdEncoding.EncodeToString(buf.Bytes()),
		Factors:      factors,
		Flags:        flagsFrom(factors),
	}
	return &Cell{
		Row:        row,
		Col:        col,
		Digit:      digit,
		Confidence: confidenceFrom(factors),
		Status:     StatusProcessed,
		Source:     quad,
		Evidence:   []Evidence{ev},
		UpdatedAt:  now,
	}, nil
}
