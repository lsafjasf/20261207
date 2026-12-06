// Package extract contains the local, offline mock extractor.
//
// It stands in for a real computer-vision pipeline: it "recognizes" node
// text regions and directed connector arrows from a whiteboard photo.
// Everything is deterministic on the image bytes and runs without network.
package extract

import (
	"crypto/sha256"
	"encoding/hex"
	"hash/fnv"
	"math/rand/v2"
)

// Version identifies the mock recognition pipeline. It is stamped onto every
// observation, run and diff range so archived JSON keeps the extraction
// version that produced it.
const Version = "mock-extractor-v0.3.0"

// RawNode is one detected shape with its text region, in photo pixels.
type RawNode struct {
	Ref        string     `json:"ref"`
	Label      string     `json:"label"`
	Candidates []string   `json:"candidates"`
	BBox       modelsBBox `json:"bbox"`
	Text       modelsText `json:"text"`
}

// RawEdge is one detected connector. DirectionConfident is false when the
// mock cannot tell which end carries the arrowhead.
type RawEdge struct {
	Ref                string     `json:"ref"`
	FromRef            string     `json:"fromRef"`
	ToRef              string     `json:"toRef"`
	Label              string     `json:"label,omitempty"`
	DirectionConfident bool       `json:"directionConfident"`
	FromAnchor         modelsBBox `json:"fromAnchor"`
	ToAnchor           modelsBBox `json:"toAnchor"`
}

// RawExtraction is the full output of one extraction pass.
type RawExtraction struct {
	Nodes []RawNode `json:"nodes"`
	Edges []RawEdge `json:"edges"`
}

// Options lets callers inject detections (used by tests and by the API's
// mock field). When Detections is nil a deterministic sample graph is
// synthesized from the image hash.
type Options struct {
	Detections *RawExtraction
}

var labelBank = []string{
	"需求", "设计", "开发", "评审", "测试", "发布", "复盘",
	"开始", "结束", "决策", "数据同步", "人工审核",
	"Start", "Review", "Build", "Test", "Deploy", "Done",
}

// SHA256Hex returns the hex digest used as the archived image fingerprint.
func SHA256Hex(image []byte) string {
	sum := sha256.Sum256(image)
	return hex.EncodeToString(sum[:])
}

func seedFor(image []byte) [32]byte {
	h := fnv.New128a()
	_, _ = h.Write(image)
	var seed [32]byte
	copy(seed[:], h.Sum(nil))
	return seed
}

// Extract runs the offline mock recognition over image.
func Extract(image []byte, _ string, opts Options) RawExtraction {
	if opts.Detections != nil {
		return *opts.Detections
	}
	return synthesize(image)
}

// synthesize builds a small deterministic candidate graph. Roughly one edge
// in eight is deliberately marked direction-unknown so the pending-edge
// workflow can be exercised end to end.
func synthesize(image []byte) RawExtraction {
	rng := rand.New(rand.NewChaCha8(seedFor(image)))

	nodeCount := 4 + rng.IntN(4)
	cols := 3
	out := RawExtraction{}
	for i := range nodeCount {
		col := i % cols
		row := i / cols
		box := modelsBBox{
			X:      60 + col*240 + rng.IntN(30),
			Y:      50 + row*200 + rng.IntN(30),
			Width:  150 + rng.IntN(40),
			Height: 80 + rng.IntN(20),
		}
		primary := labelBank[rng.IntN(len(labelBank))]
		candA := labelBank[rng.IntN(len(labelBank))]
		candB := labelBank[rng.IntN(len(labelBank))]
		out.Nodes = append(out.Nodes, RawNode{
			Ref:        nodeRef(i),
			Label:      primary,
			Candidates: dedupe([]string{primary, candA, candB}),
			BBox:       box,
			Text: modelsText{
				Label: primary,
				BBox: modelsBBox{
					X: box.X + 8, Y: box.Y + 8,
					Width: box.Width - 16, Height: 26,
				},
				Score: 70 + rng.IntN(28),
			},
		})
	}

	for i := 1; i < nodeCount; i++ {
		parent := rng.IntN(i)
		confident := rng.IntN(8) != 0
		from, to := parent, i
		if !confident && rng.IntN(2) == 0 {
			from, to = to, from
		}
		out.Edges = append(out.Edges, RawEdge{
			Ref:                edgeRef(i - 1),
			FromRef:            nodeRef(from),
			ToRef:              nodeRef(to),
			DirectionConfident: confident,
			FromAnchor:         modelsBBox{X: rng.IntN(900), Y: rng.IntN(500), Width: 12, Height: 12},
			ToAnchor:           modelsBBox{X: rng.IntN(900), Y: rng.IntN(500), Width: 12, Height: 12},
		})
	}
	return out
}

func nodeRef(i int) string { return "n" + itoa(i) }
func edgeRef(i int) string { return "e" + itoa(i) }

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [12]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := in[:0]
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
