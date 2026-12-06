package main

import "time"

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Region struct {
	X         int    `json:"x"`
	Y         int    `json:"y"`
	W         int    `json:"w"`
	H         int    `json:"h"`
	Label     string `json:"label,omitempty"`
	Sensitive bool   `json:"sensitive,omitempty"`
}

func (r Region) Rect() (int, int, int, int) {
	return r.X, r.Y, r.W, r.H
}

type PointerEvent struct {
	TimestampMS int64  `json:"timestampMs"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
	Kind        string `json:"kind"`
	WindowID    string `json:"windowId"`
	TargetLabel string `json:"targetLabel,omitempty"`
}

type Frame struct {
	ID               string   `json:"id"`
	TimestampMS      int64    `json:"timestampMs"`
	WindowID         string   `json:"windowId"`
	WindowX          int      `json:"windowX"`
	WindowY          int      `json:"windowY"`
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	SceneKey         string   `json:"sceneKey"`
	Heading          string   `json:"heading"`
	Lines            []string `json:"lines,omitempty"`
	OCRText          string   `json:"ocrText,omitempty"`
	Hotspot          *Region  `json:"hotspot,omitempty"`
	SensitiveRegions []Region `json:"sensitiveRegions,omitempty"`
	ImageAssetID     string   `json:"imageAssetId,omitempty"`
	ActionTitle      string   `json:"actionTitle,omitempty"`
	ActionDetail     string   `json:"actionDetail,omitempty"`
}

type Recording struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Source      string         `json:"source"`
	CapturedAt  string         `json:"capturedAt"`
	DurationMS  int64          `json:"durationMs"`
	WindowTitle string         `json:"windowTitle"`
	Frames      []Frame        `json:"frames"`
	Pointer     []PointerEvent `json:"pointer"`
	CreatedAt   string         `json:"createdAt"`
}

type Screenshot struct {
	AssetID  string `json:"assetId"`
	MIME     string `json:"mime"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Replaced bool   `json:"replaced,omitempty"`
	Masked   bool   `json:"masked"`
}

type PointerEvidence struct {
	TimestampMS int64 `json:"timestampMs"`
	X           int   `json:"x"`
	Y           int   `json:"y"`
}

type Step struct {
	ID              string            `json:"id"`
	Position        int               `json:"position"`
	Title           string            `json:"title"`
	Description     string            `json:"description"`
	StartMS         int64             `json:"startMs"`
	EndMS           int64             `json:"endMs"`
	ActionTimesMS   []int64           `json:"actionTimesMs,omitempty"`
	Screenshot      Screenshot        `json:"screenshot"`
	OCRText         string            `json:"ocrText"`
	ActionKey       string            `json:"actionKey"`
	Target          *Region           `json:"target,omitempty"`
	MaskedRegions   []Region          `json:"maskedRegions,omitempty"`
	SourceFrameIDs  []string          `json:"sourceFrameIds,omitempty"`
	PointerEvidence []PointerEvidence `json:"pointerEvidence,omitempty"`
	MergedCount     int               `json:"mergedCount"`
	Reviewed        bool              `json:"reviewed"`
}

type Check struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type Validation struct {
	OK        bool    `json:"ok"`
	CheckedAt string  `json:"checkedAt"`
	Version   int     `json:"version"`
	Checks    []Check `json:"checks"`
}

type Draft struct {
	ID          string      `json:"id"`
	RecordingID string      `json:"recordingId"`
	Version     int         `json:"version"`
	Status      string      `json:"status"`
	Steps       []Step      `json:"steps"`
	Validation  *Validation `json:"validation,omitempty"`
	ArchivedID  string      `json:"archivedId,omitempty"`
	CreatedAt   string      `json:"createdAt"`
	UpdatedAt   string      `json:"updatedAt"`
}

type ArchiveSummary struct {
	ID            string `json:"id"`
	RecordingID   string `json:"recordingId"`
	RecordingName string `json:"recordingName"`
	Version       int    `json:"version"`
	StepCount     int    `json:"stepCount"`
	ArchivedAt    string `json:"archivedAt"`
	File          string `json:"file"`
	MergedSteps   int    `json:"mergedSteps"`
	MaskedShots   int    `json:"maskedShots"`
}

type Failure struct {
	ID          string   `json:"id"`
	RecordingID string   `json:"recordingId"`
	DraftID     string   `json:"draftId"`
	Stage       string   `json:"stage"`
	Code        string   `json:"code"`
	Message     string   `json:"message"`
	Details     []string `json:"details,omitempty"`
	CreatedAt   string   `json:"createdAt"`
}

type Archive struct {
	SchemaVersion      int              `json:"schemaVersion"`
	ID                 string           `json:"id"`
	Recording          RecordingSummary `json:"recording"`
	InstructionVersion int              `json:"instructionVersion"`
	ArchivedAt         string           `json:"archivedAt"`
	ReviewedAt         string           `json:"reviewedAt"`
	Steps              []ArchiveStep    `json:"steps"`
	Validation         Validation       `json:"validation"`
	Metadata           ArchiveMetadata  `json:"metadata"`
}

type RecordingSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Source      string `json:"source"`
	CapturedAt  string `json:"capturedAt"`
	DurationMS  int64  `json:"durationMs"`
	WindowTitle string `json:"windowTitle"`
}

type ArchiveStep struct {
	ID              string            `json:"id"`
	Position        int               `json:"position"`
	Title           string            `json:"title"`
	Description     string            `json:"description"`
	StartMS         int64             `json:"startMs"`
	EndMS           int64             `json:"endMs"`
	ActionTimesMS   []int64           `json:"actionTimesMs"`
	Screenshot      Screenshot        `json:"screenshot"`
	OCRText         string            `json:"ocrText"`
	Target          *Region           `json:"target,omitempty"`
	MaskedRegions   []Region          `json:"maskedRegions,omitempty"`
	MergedCount     int               `json:"mergedCount"`
	SourceFrameIDs  []string          `json:"sourceFrameIds,omitempty"`
	PointerEvidence []PointerEvidence `json:"pointerEvidence,omitempty"`
}

type ArchiveMetadata struct {
	Generator      string `json:"generator"`
	LocalOnly      bool   `json:"localOnly"`
	MockRecognizer bool   `json:"mockRecognizer"`
	Reviewer       string `json:"reviewer"`
}

type State struct {
	Recordings []*Recording     `json:"recordings"`
	Drafts     []*Draft         `json:"drafts"`
	Archives   []ArchiveSummary `json:"archives"`
	Failures   []Failure        `json:"failures"`
	Assets     []Asset          `json:"assets"`
}

type Asset struct {
	ID        string `json:"id"`
	MIME      string `json:"mime"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	File      string `json:"file"`
	CreatedAt string `json:"createdAt"`
}

func nowString() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
