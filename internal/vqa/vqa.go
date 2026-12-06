// Package vqa is a mock visual-question-answering engine. Every
// conclusion is grounded to one specific object instance; it never
// substitutes a similar-looking (e.g. same-color) object for the
// original evidence.
package vqa

import (
	"fmt"
	"sort"
	"strings"

	"vqasvc/internal/scene"
)

// Result is the engine's conclusion for one question.
type Result struct {
	Text       string   `json:"text"`
	ObjectID   string   `json:"object_id,omitempty"`
	Ambiguous  bool     `json:"ambiguous,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
}

// Engine answers questions against a scene snapshot.
type Engine struct{}

// NewEngine creates the mock engine.
func NewEngine() *Engine { return &Engine{} }

var qualifiers = map[string]string{
	"左": "leftmost", "left": "leftmost",
	"右": "rightmost", "right": "rightmost",
}

// Resolve answers a question against the current scene. When several
// instances match, a positional qualifier (左/右, left/right) picks
// one; otherwise the question is reported as ambiguous.
func (e *Engine) Resolve(sc *scene.Scene, question string) Result {
	q := strings.ToLower(question)
	label := matchLabel(sc, q)
	if label == "" {
		return Result{Text: "画面中没有问题所指的对象，无法回答"}
	}
	matches := objectsWithLabel(sc, label)
	target, ok := pickInstance(matches, q)
	if !ok {
		ids := make([]string, 0, len(matches))
		for _, o := range matches {
			ids = append(ids, o.ID)
		}
		return Result{
			Text:       fmt.Sprintf("画面中有 %d 个 %s，请用“左/右”指明具体实例", len(matches), label),
			Ambiguous:  true,
			Candidates: ids,
		}
	}
	return Result{Text: describe(sc, target, q), ObjectID: target.ID}
}

// Regenerate re-answers for the SAME object instance as the original
// evidence. If that object no longer exists, the answer degrades to
// "unanswerable" — a same-color stand-in is never accepted.
func (e *Engine) Regenerate(sc *scene.Scene, question, objectID string) Result {
	obj, ok := sc.Objects[objectID]
	if !ok {
		return Result{Text: fmt.Sprintf("原证据对象 %s 已不存在，且不允许用相似颜色对象替代，无法回答", objectID)}
	}
	return Result{Text: describe(sc, obj, strings.ToLower(question)), ObjectID: obj.ID}
}

func matchLabel(sc *scene.Scene, q string) string {
	labels := map[string]bool{}
	for _, o := range sc.Objects {
		labels[o.Label] = true
	}
	best := ""
	for label := range labels {
		if strings.Contains(q, strings.ToLower(label)) && len(label) > len(best) {
			best = label
		}
	}
	return best
}

func objectsWithLabel(sc *scene.Scene, label string) []*scene.Object {
	var out []*scene.Object
	for _, o := range sc.Objects {
		if o.Label == label {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Box.X < out[j].Box.X })
	return out
}

func pickInstance(matches []*scene.Object, q string) (*scene.Object, bool) {
	if len(matches) == 1 {
		return matches[0], true
	}
	for kw, how := range qualifiers {
		if strings.Contains(q, kw) {
			if how == "leftmost" {
				return matches[0], true
			}
			return matches[len(matches)-1], true
		}
	}
	return nil, false
}

func describe(sc *scene.Scene, o *scene.Object, q string) string {
	occluders := occludedBy(sc, o)
	occlusion := ""
	if len(occluders) > 0 {
		occlusion = fmt.Sprintf("（部分被 %s 遮挡）", strings.Join(occluders, ", "))
	}
	switch {
	case strings.Contains(q, "颜色") || strings.Contains(q, "color"):
		return fmt.Sprintf("%s 是%s的%s", o.Label, o.Color, occlusion)
	case strings.Contains(q, "哪里") || strings.Contains(q, "where"):
		return fmt.Sprintf("%s 位于区域 (%d,%d,%d,%d)%s", o.Label, o.Box.X, o.Box.Y, o.Box.W, o.Box.H, occlusion)
	case strings.Contains(q, "几") || strings.Contains(q, "how many"):
		n := 0
		for _, other := range sc.Objects {
			if other.Label == o.Label {
				n++
			}
		}
		return fmt.Sprintf("画面中有 %d 个 %s%s", n, o.Label, occlusion)
	default:
		return fmt.Sprintf("%s：%s色，位于 (%d,%d,%d,%d)%s", o.Label, o.Color, o.Box.X, o.Box.Y, o.Box.W, o.Box.H, occlusion)
	}
}

func occludedBy(sc *scene.Scene, o *scene.Object) []string {
	var out []string
	for _, other := range sc.Objects {
		if other.ID != o.ID && other.Z > o.Z && other.Box.Intersects(o.Box) {
			out = append(out, other.ID)
		}
	}
	sort.Strings(out)
	return out
}
