package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"sort"
	"strings"
)

type stepPatch struct {
	Title         *string  `json:"title"`
	Description   *string  `json:"description"`
	StartMS       *int64   `json:"startMs"`
	EndMS         *int64   `json:"endMs"`
	ActionTimesMS *[]int64 `json:"actionTimesMs"`
}

func (a *App) handleUpdateStep(w http.ResponseWriter, r *http.Request) {
	var patch stepPatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	draftID, stepID := r.PathValue("id"), r.PathValue("stepID")
	var updated *Draft
	status, code, message := http.StatusOK, "", ""
	err := a.store.Update(func(state *State) error {
		draft, step, err := mutableStep(state, draftID, stepID)
		if err != nil {
			return err
		}
		if draft.Status == "archived" {
			status, code, message = http.StatusConflict, "already_archived", "已归档说明不可再编辑"
			return nil
		}
		if patch.Title != nil {
			title := strings.TrimSpace(*patch.Title)
			if title == "" {
				status, code, message = http.StatusBadRequest, "empty_title", "步骤标题不能为空"
				return nil
			}
			if len([]rune(title)) > 80 {
				status, code, message = http.StatusBadRequest, "title_too_long", "步骤标题最多 80 个字符"
				return nil
			}
			step.Title = title
		}
		if patch.Description != nil {
			description := strings.TrimSpace(*patch.Description)
			if len([]rune(description)) > 1000 {
				status, code, message = http.StatusBadRequest, "description_too_long", "步骤说明最多 1000 个字符"
				return nil
			}
			step.Description = description
		}
		if patch.StartMS != nil {
			step.StartMS = *patch.StartMS
		}
		if patch.EndMS != nil {
			step.EndMS = *patch.EndMS
		}
		if patch.ActionTimesMS != nil {
			timestamps := append([]int64(nil), (*patch.ActionTimesMS)...)
			sort.Slice(timestamps, func(i, j int) bool { return timestamps[i] < timestamps[j] })
			step.ActionTimesMS = timestamps
		}
		step.Reviewed = false
		draft.Version++
		draft.Validation = nil
		draft.Status = "review"
		draft.UpdatedAt = nowString()
		updated = draft
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			notFound(w)
			return
		}
		serverError(w, err)
		return
	}
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": updated, "step": findStep(updated, stepID)})
}

func (a *App) handleDeleteStep(w http.ResponseWriter, r *http.Request) {
	draftID, stepID := r.PathValue("id"), r.PathValue("stepID")
	var updated *Draft
	status, code, message := http.StatusOK, "", ""
	err := a.store.Update(func(state *State) error {
		draft, _, err := mutableStep(state, draftID, stepID)
		if err != nil {
			return err
		}
		if draft.Status == "archived" {
			status, code, message = http.StatusConflict, "already_archived", "已归档说明不可再编辑"
			return nil
		}
		steps := make([]Step, 0, len(draft.Steps))
		for _, step := range draft.Steps {
			if step.ID != stepID {
				steps = append(steps, step)
			}
		}
		for i := range steps {
			steps[i].Position = i + 1
		}
		draft.Steps = steps
		draft.Version++
		draft.Validation = nil
		draft.Status = "review"
		draft.UpdatedAt = nowString()
		updated = draft
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			notFound(w)
			return
		}
		serverError(w, err)
		return
	}
	if code != "" {
		writeError(w, status, code, message)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": updated})
}

func (a *App) handleReviewStep(w http.ResponseWriter, r *http.Request) {
	var review struct {
		Reviewed *bool `json:"reviewed"`
	}
	if err := decodeJSON(w, r, &review); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if review.Reviewed == nil {
		writeError(w, http.StatusBadRequest, "missing_reviewed", "需要 reviewed 字段")
		return
	}
	draftID, stepID := r.PathValue("id"), r.PathValue("stepID")
	var updated *Draft
	err := a.store.Update(func(state *State) error {
		draft, step, err := mutableStep(state, draftID, stepID)
		if err != nil {
			return err
		}
		if draft.Status == "archived" {
			return errors.New("已归档说明不可再编辑")
		}
		step.Reviewed = *review.Reviewed
		draft.Validation = nil
		draft.UpdatedAt = nowString()
		updated = draft
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			notFound(w)
			return
		}
		writeError(w, http.StatusConflict, "review_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": updated})
}

func (a *App) handleReviewAll(w http.ResponseWriter, r *http.Request) {
	draftID := r.PathValue("id")
	var updated *Draft
	err := a.store.Update(func(state *State) error {
		draft, err := findDraft(state, draftID)
		if err != nil {
			return err
		}
		if draft.Status == "archived" {
			return errors.New("已归档说明不可再编辑")
		}
		for i := range draft.Steps {
			draft.Steps[i].Reviewed = true
		}
		draft.Validation = nil
		draft.UpdatedAt = nowString()
		updated = draft
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			notFound(w)
			return
		}
		writeError(w, http.StatusConflict, "review_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": updated})
}

func (a *App) handleReplaceScreenshot(w http.ResponseWriter, r *http.Request) {
	draftID, stepID := r.PathValue("id"), r.PathValue("stepID")
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload", "截图上传失败或超过 12 MB")
		return
	}
	file, _, err := r.FormFile("screenshot")
	if err != nil {
		file, _, err = r.FormFile("file")
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing_screenshot", "请选择 screenshot 文件")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 12<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "read_failed", "无法读取截图")
		return
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		writeError(w, http.StatusBadRequest, "unsupported_image", "仅支持 PNG、JPEG 或 GIF 截图")
		return
	}
	bounds := decoded.Bounds()
	if bounds.Dx() > 8000 || bounds.Dy() > 8000 || bounds.Dx() < 120 || bounds.Dy() < 80 {
		writeError(w, http.StatusBadRequest, "invalid_dimensions", "截图尺寸需在 120×80 到 8000×8000 之间")
		return
	}

	var masks []Region
	var sourceWidth, sourceHeight int
	archived := false
	err = a.store.View(func(state *State) error {
		draft, step, err := mutableStep(state, draftID, stepID)
		if err != nil {
			return err
		}
		archived = draft.Status == "archived"
		masks = append([]Region(nil), step.MaskedRegions...)
		sourceWidth, sourceHeight = step.Screenshot.Width, step.Screenshot.Height
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			notFound(w)
			return
		}
		serverError(w, err)
		return
	}
	if archived {
		writeError(w, http.StatusConflict, "already_archived", "已归档说明不可替换截图")
		return
	}
	encoded, width, height, err := maskScreenshot(decoded, masks, sourceWidth, sourceHeight)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mask_failed", err.Error())
		return
	}
	assetID := newID("shot")
	asset := Asset{
		ID: assetID, MIME: "image/png", Width: width, Height: height,
		File: assetID + ".png", CreatedAt: nowString(),
	}
	if err := a.store.WriteAsset(asset, encoded); err != nil {
		serverError(w, err)
		return
	}

	var updated *Draft
	err = a.store.Update(func(state *State) error {
		draft, step, err := mutableStep(state, draftID, stepID)
		if err != nil {
			return err
		}
		step.Screenshot = Screenshot{
			AssetID: asset.ID, MIME: asset.MIME, Width: asset.Width, Height: asset.Height,
			Replaced: true, Masked: len(step.MaskedRegions) > 0,
		}
		step.Reviewed = false
		draft.Version++
		draft.Validation = nil
		draft.Status = "review"
		draft.UpdatedAt = nowString()
		updated = draft
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			notFound(w)
			return
		}
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": updated, "step": findStep(updated, stepID)})
}

func maskScreenshot(source image.Image, masks []Region, sourceW, sourceH int) ([]byte, int, int, error) {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(canvas, canvas.Bounds(), source, bounds.Min, draw.Src)
	if sourceW <= 0 {
		sourceW = width
	}
	if sourceH <= 0 {
		sourceH = height
	}
	for _, mask := range masks {
		x := mask.X * width / sourceW
		y := mask.Y * height / sourceH
		w := mask.W * width / sourceW
		h := mask.H * height / sourceH
		rect := image.Rect(x, y, x+w, y+h).Intersect(canvas.Bounds())
		if rect.Empty() {
			continue
		}
		draw.Draw(canvas, rect, image.NewUniform(color.NRGBA{R: 17, G: 24, B: 39, A: 255}), image.Point{}, draw.Src)
		stripe := color.NRGBA{R: 45, G: 56, B: 72, A: 255}
		for line := rect.Min.Y; line < rect.Max.Y; line += 12 {
			for xPos := rect.Min.X; xPos < rect.Max.X; xPos++ {
				yPos := line + (xPos - rect.Min.X)
				if yPos >= rect.Min.Y && yPos < rect.Max.Y {
					canvas.Set(xPos, yPos, stripe)
				}
			}
		}
	}
	var output bytes.Buffer
	if err := png.Encode(&output, canvas); err != nil {
		return nil, 0, 0, err
	}
	return output.Bytes(), width, height, nil
}

func mutableStep(state *State, draftID, stepID string) (*Draft, *Step, error) {
	draft, err := findDraft(state, draftID)
	if err != nil {
		return nil, nil, err
	}
	for i := range draft.Steps {
		if draft.Steps[i].ID == stepID {
			return draft, &draft.Steps[i], nil
		}
	}
	return nil, nil, ErrNotFound
}

func findDraft(state *State, draftID string) (*Draft, error) {
	for _, draft := range state.Drafts {
		if draft.ID == draftID {
			return draft, nil
		}
	}
	return nil, ErrNotFound
}

func findStep(draft *Draft, stepID string) *Step {
	if draft == nil {
		return nil
	}
	for i := range draft.Steps {
		if draft.Steps[i].ID == stepID {
			return &draft.Steps[i]
		}
	}
	return nil
}
