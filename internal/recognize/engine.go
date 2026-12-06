package recognize

import (
	"fmt"
	"image"
	"time"

	"notescribe/internal/model"
)

const SourceMock = "mock-recognizer-v1"

// Result 是一次识别运行的产物：新增/更新的词条与失败记录。
type Result struct {
	Words    []model.Word
	Failures []model.Failure
}

// Engine 用本地 mock 模拟 OCR/手写识别，全程保留笔迹框。
type Engine struct {
	now func() time.Time
}

func NewEngine() *Engine {
	return &Engine{now: time.Now}
}

// Recognize 对样本 token 生成多候选；已确认词条不会被重新识别覆盖。
func (e *Engine) Recognize(page model.Page, sample Sample, existing []model.Word, version int) Result {
	confirmed := make(map[string]bool)
	contextWords := make([]string, 0)
	for _, w := range existing {
		if w.Status == model.StatusConfirmed {
			confirmed[w.Token] = true
			contextWords = append(contextWords, w.Selected)
		}
	}
	res := Result{}
	order := 0
	for _, tok := range sample.Tokens {
		wordID := fmt.Sprintf("%s-w%02d", page.ID, order)
		created := e.now().UTC()
		if confirmed[tok.Token] {
			order++
			continue
		}
		base, ok := Lexicon[tok.Token]
		if !ok {
			if illegible(tok.Token) {
				res.Failures = append(res.Failures, model.Failure{
					ID:           fmt.Sprintf("%s-f%02d", page.ID, order),
					PageID:       page.ID,
					WordID:       wordID,
					Token:        tok.Token,
					Reason:       "illegible scribble: no candidate above threshold",
					Source:       SourceMock,
					Status:       "open",
					RecognitionV: version,
					CreatedAt:    created,
				})
				res.Words = append(res.Words, model.Word{
					ID: wordID, PageID: page.ID, Order: order, Token: tok.Token,
					BBox: tok.BBox, Status: model.StatusFailed, Stage: 1,
					RecognitionVer: version, Source: SourceMock,
					Candidates: []model.Candidate{}, CreatedAt: created, UpdatedAt: created,
				})
				order++
				continue
			}
			base = []model.Candidate{{Value: tok.Token, Confidence: 0.82, Source: "direct-match"}}
		}
		ranked := RankCandidates(tok.Token, base, contextWords, len(contextWords))
		contextWords = append(contextWords, ranked[0].Value)
		res.Words = append(res.Words, model.Word{
			ID: wordID, PageID: page.ID, Order: order, Token: tok.Token,
			BBox: tok.BBox, Candidates: ranked, Selected: ranked[0].Value,
			Status: model.StatusPending, Stage: 1, RecognitionVer: version,
			Source: SourceMock, CreatedAt: created, UpdatedAt: created,
		})
		order++
	}
	return res
}

// WriteInk 为词条写出局部笔迹图，路径写入数据目录。
func (e *Engine) WriteInk(dataDir, pageID string, w model.Word, seed int) (string, error) {
	rect := image.Rect(w.BBox.X, w.BBox.Y, w.BBox.X+w.BBox.Width, w.BBox.Y+w.BBox.Height)
	return WriteInkCrop(dataDir, pageID, w.ID, rect, seed)
}

func illegible(token string) bool {
	for _, r := range token {
		if r != '?' && r != '#' {
			return false
		}
	}
	return len(token) >= 3
}
