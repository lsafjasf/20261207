package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type frameSegment struct {
	Signature string
	Frames    []Frame
	StartMS   int64
	EndMS     int64
}

func AnalyzeRecording(store *Store, recording *Recording, version int) (*Draft, error) {
	segments := detectSegments(recording.Frames)
	candidates := make([]Step, 0, len(segments))
	for idx, segment := range segments {
		clicks := clicksInSegment(recording.Pointer, segment)
		frame := representativeFrame(segment.Frames)
		if idx == 0 && len(clicks) == 0 && frame.Hotspot == nil {
			continue
		}
		if len(clicks) == 0 && frame.ActionTitle == "" {
			continue
		}
		key := actionKey(frame)
		if key == "" {
			continue
		}
		masks := sensitiveMasks(frame.SensitiveRegions)
		asset, err := createScreenshotAsset(store, recording.ID, frame, masks)
		if err != nil {
			return nil, err
		}
		evidence := make([]PointerEvidence, 0, len(clicks))
		actionTimes := make([]int64, 0, len(clicks))
		for _, click := range clicks {
			evidence = append(evidence, PointerEvidence{TimestampMS: click.TimestampMS, X: click.X, Y: click.Y})
			actionTimes = append(actionTimes, click.TimestampMS)
		}
		title := strings.TrimSpace(frame.ActionTitle)
		if title == "" && frame.Hotspot != nil {
			title = "点击「" + frame.Hotspot.Label + "」"
		}
		if title == "" {
			title = "画面变化"
		}
		screenshot := Screenshot{
			AssetID: asset.ID,
			MIME:    asset.MIME,
			Width:   asset.Width,
			Height:  asset.Height,
			Masked:  len(masks) > 0,
		}
		step := Step{
			ID:              newID("step"),
			Title:           title,
			Description:     strings.TrimSpace(frame.ActionDetail),
			StartMS:         segment.StartMS,
			EndMS:           segment.EndMS,
			ActionTimesMS:   actionTimes,
			Screenshot:      screenshot,
			OCRText:         redactSensitiveText(mockRecognize(frame), masks),
			ActionKey:       key,
			Target:          cloneRegion(frame.Hotspot),
			MaskedRegions:   masks,
			SourceFrameIDs:  frameIDs(segment.Frames),
			PointerEvidence: evidence,
			MergedCount:     max(1, len(actionTimes)),
		}
		candidates = append(candidates, step)
	}

	steps := mergeRepeatedSteps(candidates)
	sort.SliceStable(steps, func(i, j int) bool {
		if steps[i].StartMS == steps[j].StartMS {
			return steps[i].EndMS < steps[j].EndMS
		}
		return steps[i].StartMS < steps[j].StartMS
	})
	for i := range steps {
		steps[i].Position = i + 1
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("no actionable screen changes detected")
	}

	draft := &Draft{
		ID:          newID("draft"),
		RecordingID: recording.ID,
		Version:     version,
		Status:      "review",
		Steps:       steps,
		CreatedAt:   nowString(),
		UpdatedAt:   nowString(),
	}
	return draft, nil
}

func detectSegments(frames []Frame) []frameSegment {
	if len(frames) == 0 {
		return nil
	}
	segments := make([]frameSegment, 0, len(frames))
	for _, frame := range frames {
		signature := visualSignature(frame)
		if len(segments) == 0 || segments[len(segments)-1].Signature != signature {
			segments = append(segments, frameSegment{
				Signature: signature,
				StartMS:   frame.TimestampMS,
				EndMS:     frame.TimestampMS,
				Frames:    []Frame{frame},
			})
			continue
		}
		last := &segments[len(segments)-1]
		last.Frames = append(last.Frames, frame)
		if frame.TimestampMS > last.EndMS {
			last.EndMS = frame.TimestampMS
		}
	}
	return segments
}

func visualSignature(frame Frame) string {
	if frame.SceneKey != "" {
		return "scene:" + frame.SceneKey
	}
	if frame.ImageAssetID != "" {
		return "asset:" + frame.ImageAssetID
	}
	raw := strings.Join([]string{frame.Heading, strings.Join(frame.Lines, "|")}, "\x00")
	sum := sha256.Sum256([]byte(raw))
	return "visual:" + hex.EncodeToString(sum[:8])
}

func clicksInSegment(events []PointerEvent, segment frameSegment) []PointerEvent {
	var clicks []PointerEvent
	for _, event := range events {
		if event.Kind != "click" {
			continue
		}
		if event.TimestampMS >= segment.StartMS && event.TimestampMS <= segment.EndMS {
			clicks = append(clicks, event)
		}
	}
	sort.Slice(clicks, func(i, j int) bool { return clicks[i].TimestampMS < clicks[j].TimestampMS })
	return clicks
}

func representativeFrame(frames []Frame) Frame {
	if len(frames) == 0 {
		return Frame{}
	}
	best := frames[0]
	bestScore := abs(best.WindowX) + abs(best.WindowY)
	for _, frame := range frames {
		score := abs(frame.WindowX) + abs(frame.WindowY)
		if score < bestScore {
			best, bestScore = frame, score
		}
	}
	return best
}

func actionKey(frame Frame) string {
	title := strings.ToLower(strings.TrimSpace(frame.ActionTitle))
	title = strings.Join(strings.Fields(title), "")
	target := ""
	if frame.Hotspot != nil {
		target = strings.ToLower(strings.TrimSpace(frame.Hotspot.Label))
	}
	if title == "" && target == "" {
		return ""
	}
	return title + "|" + target
}

func sensitiveMasks(regions []Region) []Region {
	masks := make([]Region, 0, len(regions))
	for _, region := range regions {
		if region.Sensitive {
			masks = append(masks, region)
		}
	}
	return masks
}

func createScreenshotAsset(store *Store, recordingID string, frame Frame, masks []Region) (Asset, error) {
	assetID := newID("shot")
	file := assetID + ".svg"
	data := renderScreenshotSVG(frame, masks)
	asset := Asset{
		ID:        assetID,
		MIME:      "image/svg+xml",
		Width:     frame.Width,
		Height:    frame.Height,
		File:      file,
		CreatedAt: nowString(),
	}
	if err := store.WriteAsset(asset, data); err != nil {
		return Asset{}, err
	}
	return asset, nil
}

func mergeRepeatedSteps(input []Step) []Step {
	merged := make([]Step, 0, len(input))
	index := make(map[string]int)
	for _, step := range input {
		if existingIdx, ok := index[step.ActionKey]; ok {
			existing := &merged[existingIdx]
			if step.StartMS < existing.StartMS {
				existing.StartMS = step.StartMS
			}
			if step.EndMS > existing.EndMS {
				existing.EndMS = step.EndMS
			}
			existing.ActionTimesMS = append(existing.ActionTimesMS, step.ActionTimesMS...)
			sort.Slice(existing.ActionTimesMS, func(i, j int) bool {
				return existing.ActionTimesMS[i] < existing.ActionTimesMS[j]
			})
			existing.PointerEvidence = append(existing.PointerEvidence, step.PointerEvidence...)
			sort.Slice(existing.PointerEvidence, func(i, j int) bool {
				return existing.PointerEvidence[i].TimestampMS < existing.PointerEvidence[j].TimestampMS
			})
			existing.SourceFrameIDs = append(existing.SourceFrameIDs, step.SourceFrameIDs...)
			existing.MergedCount += step.MergedCount
			if existing.Description == "" {
				existing.Description = step.Description
			}
			continue
		}
		index[step.ActionKey] = len(merged)
		merged = append(merged, step)
	}
	return merged
}

func frameIDs(frames []Frame) []string {
	ids := make([]string, 0, len(frames))
	for _, frame := range frames {
		ids = append(ids, frame.ID)
	}
	return ids
}

func cloneRegion(region *Region) *Region {
	if region == nil {
		return nil
	}
	copy := *region
	return &copy
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

var (
	emailPattern   = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	phonePattern   = regexp.MustCompile(`(?:\+?86[\s-]?)?1[3-9]\d[\s-]?\d{4}[\s-]?\d{4}`)
	accountPattern = regexp.MustCompile(`\b\d{4}[\s-]?\d{4}[\s-]?\d{4}[\s-]?\d{4}\b`)
)

func redactSensitiveText(text string, masks []Region) string {
	if len(masks) == 0 {
		return text
	}
	text = emailPattern.ReplaceAllString(text, "[邮箱已遮挡]")
	text = phonePattern.ReplaceAllString(text, "[手机号已遮挡]")
	text = accountPattern.ReplaceAllString(text, "[账号已遮挡]")
	return text
}
