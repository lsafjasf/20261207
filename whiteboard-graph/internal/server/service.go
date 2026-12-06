// Package server wires the store, extractor and graph rules into an API.
package server

import (
	"errors"
	"fmt"
	"time"

	"whiteboardgraph/internal/extract"
	"whiteboardgraph/internal/graph"
	"whiteboardgraph/internal/models"
	"whiteboardgraph/internal/store"
)

// Service holds the application use cases.
type Service struct {
	Store *store.Store
}

// ExtractRequest is the multipart form payload.
type ExtractRequest struct {
	ImageName  string
	ImageBytes []byte
	Detections *extract.RawExtraction
}

// Extract runs a new recognition batch and merges it without overwriting
// any already-confirmed node or edge.
func (s *Service) Extract(actor store.Actor, boardID string, req ExtractRequest) (*models.Board, error) {
	if len(req.ImageBytes) == 0 {
		return nil, fmt.Errorf("%w: image is required", store.ErrBadRequest)
	}

	raw := extract.Extract(req.ImageBytes, req.ImageName, extract.Options{Detections: req.Detections})

	return s.Store.Update(actor, boardID, func(b *models.Board) (store.Action, string, error) {
		b.RunCounter++
		run := models.Run{
			ID:          fmt.Sprintf("run-%04d", b.RunCounter),
			Number:      b.RunCounter,
			Version:     extract.Version,
			ImageName:   req.ImageName,
			ImageSHA256: extract.SHA256Hex(req.ImageBytes),
			ImageBytes:  int64(len(req.ImageBytes)),
			At:          time.Now().UTC(),
			TriggeredBy: actor.Name,
			Status:      "merged",
		}
		report := graph.Merge(b, raw, &run)
		b.Runs = append(b.Runs, run)
		_ = report
		return store.ActionExtract, run.ID, nil
	})
}

// MoveNode drags a node to a new canvas position, retaining its original
// coordinates and appending a position-change record.
func (s *Service) MoveNode(actor store.Actor, boardID, nodeID string, to models.Point) (*models.Board, error) {
	return s.Store.Update(actor, boardID, func(b *models.Board) (store.Action, string, error) {
		n := findNode(b, nodeID)
		if n == nil {
			return "", "", fmt.Errorf("%w: node %s", store.ErrNotFound, nodeID)
		}
		if n.Position == to {
			return "", "", fmt.Errorf("%w: position unchanged", store.ErrBadRequest)
		}
		n.Changes = append(n.Changes, models.PositionChange{
			From: n.Position, To: to,
			Changed: time.Now().UTC(), By: actor.Name,
		})
		n.Position = to
		return store.ActionMoveNode, nodeID, nil
	})
}

// RelabelNode changes the label (including choosing a mock candidate).
func (s *Service) RelabelNode(actor store.Actor, boardID, nodeID, label string) (*models.Board, error) {
	if label == "" {
		return nil, fmt.Errorf("%w: label required", store.ErrBadRequest)
	}
	return s.Store.Update(actor, boardID, func(b *models.Board) (store.Action, string, error) {
		n := findNode(b, nodeID)
		if n == nil {
			return "", "", fmt.Errorf("%w: node %s", store.ErrNotFound, nodeID)
		}
		n.Label = label
		return store.ActionLabelNode, nodeID, nil
	})
}

// CorrectEdge rewires an edge and marks its direction as human-resolved.
func (s *Service) CorrectEdge(actor store.Actor, boardID, edgeID, fromID, toID string) (*models.Board, error) {
	return s.Store.Update(actor, boardID, func(b *models.Board) (store.Action, string, error) {
		e := findEdge(b, edgeID)
		if e == nil {
			return "", "", fmt.Errorf("%w: edge %s", store.ErrNotFound, edgeID)
		}
		if findNode(b, fromID) == nil || findNode(b, toID) == nil {
			return "", "", fmt.Errorf("%w: endpoint node missing", store.ErrBadRequest)
		}
		e.From.NodeID = fromID
		e.To.NodeID = toID
		e.Undeterminable = false
		e.DirectionConfident = true
		b.Warnings = graph.Validate(b)
		return store.ActionCorrectEdge, edgeID, nil
	})
}

// SetStatus confirms or rejects a node or edge. Confirmed objects are
// protected from later extraction runs.
func (s *Service) SetStatus(actor store.Actor, boardID, kind, id string, status models.Status) (*models.Board, error) {
	action := store.ActionConfirm
	if status == models.StatusRejected {
		action = store.ActionReject
	}
	if status != models.StatusConfirmed && status != models.StatusRejected {
		return nil, fmt.Errorf("%w: status must be confirmed or rejected", store.ErrBadRequest)
	}

	return s.Store.Update(actor, boardID, func(b *models.Board) (store.Action, string, error) {
		now := time.Now().UTC()
		switch kind {
		case "nodes":
			n := findNode(b, id)
			if n == nil {
				return "", "", fmt.Errorf("%w: node %s", store.ErrNotFound, id)
			}
			n.Status, n.ConfirmedBy, n.ConfirmedAt = status, actor.Name, &now
		case "edges":
			e := findEdge(b, id)
			if e == nil {
				return "", "", fmt.Errorf("%w: edge %s", store.ErrNotFound, id)
			}
			if e.Undeterminable && status == models.StatusConfirmed {
				return "", "", fmt.Errorf("%w: 无法判定方向的连线必须先修正依赖再确认", store.ErrBadRequest)
			}
			e.Status, e.ConfirmedBy, e.ConfirmedAt = status, actor.Name, &now
		default:
			return "", "", fmt.Errorf("%w: kind must be nodes or edges", store.ErrBadRequest)
		}
		b.Warnings = graph.Validate(b)
		return action, kind + "/" + id, nil
	})
}

func findNode(b *models.Board, id string) *models.Node {
	for _, n := range b.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

func findEdge(b *models.Board, id string) *models.Edge {
	for _, e := range b.Edges {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// AsStatusError maps store sentinels to HTTP-friendly errors.
func AsStatusError(err error) int {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return 404
	case errors.Is(err, store.ErrForbidden):
		return 403
	case errors.Is(err, store.ErrBadRequest):
		return 400
	default:
		return 500
	}
}
