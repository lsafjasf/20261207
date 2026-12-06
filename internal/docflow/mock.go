package docflow

const (
	pageWidth  = 595.0
	pageHeight = 842.0
)

// mockLayout returns geometry for a two-page scanned document with two
// columns on page 1, a single column on page 2 and a spanning table.
func mockColumns(docID string) []Column {
	return []Column{
		{ID: docID + "-p1-c1", Page: 1, BBox: BBox{X: 40, Y: 70, W: 245, H: 700}},
		{ID: docID + "-p1-c2", Page: 1, BBox: BBox{X: 310, Y: 70, W: 245, H: 700}},
		{ID: docID + "-p2-c1", Page: 2, BBox: BBox{X: 40, Y: 70, W: 515, H: 700}},
	}
}

// mockLayoutBlocks stands in for the layout-analysis engine.
func mockLayoutBlocks(docID string, version int) []Block {
	mk := func(id string, page int, b BBox, text, col string) Block {
		return Block{ID: docID + "-" + id, Page: page, Type: BlockLayout,
			Text: text, BBox: b, ColumnID: col, Version: version}
	}
	p1c1 := docID + "-p1-c1"
	p1c2 := docID + "-p1-c2"
	p2c1 := docID + "-p2-c1"
	return []Block{
		mk("b-title", 1, BBox{X: 40, Y: 70, W: 515, H: 40}, "标题：跨页报告 v"+itoa(version), ""),
		mk("b-l1", 1, BBox{X: 48, Y: 130, W: 225, H: 90}, "左栏第一段 v"+itoa(version), p1c1),
		mk("b-r1", 1, BBox{X: 318, Y: 130, W: 225, H: 90}, "右栏第一段 v"+itoa(version), p1c2),
		mk("b-l2", 1, BBox{X: 48, Y: 250, W: 225, H: 110}, "左栏第二段（含脚注锚点）v"+itoa(version), p1c1),
		mk("b-r2", 1, BBox{X: 318, Y: 250, W: 225, H: 110}, "右栏第二段 v"+itoa(version), p1c2),
		mk("b-p2-1", 2, BBox{X: 48, Y: 130, W: 495, H: 120}, "第二页正文 v"+itoa(version), p2c1),
		mk("b-p2-2", 2, BBox{X: 48, Y: 300, W: 495, H: 120}, "第二页结论 v"+itoa(version), p2c1),
	}
}

// mockTableBlocks produces a table split across both pages, sharing one
// table id so the association survives re-parsing.
func mockTableBlocks(docID string, version int) []Block {
	tableID := docID + "-tbl-1"
	return []Block{
		{
			ID: docID + "-t-part1", Page: 1, Type: BlockTable, Version: version,
			TableID: tableID, Text: "跨页表格（第 1 部分）v" + itoa(version),
			BBox: BBox{X: 40, Y: 420, W: 515, H: 160},
			Cells: []Cell{
				{Row: 0, Col: 0, Text: "项目"},
				{Row: 0, Col: 1, Text: "数值"},
				{Row: 1, Col: 0, Text: "alpha"},
				{Row: 1, Col: 1, Text: itoa(100 + version)},
			},
			Refs: []Ref{{
				BlockID:    docID + "-t-part2",
				Kind:       "table-continuation",
				SourceBBox: BBox{X: 540, Y: 500, W: 12, H: 12},
				TargetBBox: BBox{X: 48, Y: 130, W: 12, H: 12},
			}},
		},
		{
			ID: docID + "-t-part2", Page: 2, Type: BlockTable, Version: version,
			TableID: tableID, Text: "跨页表格（第 2 部分）v" + itoa(version),
			BBox: BBox{X: 40, Y: 470, W: 515, H: 120},
			Cells: []Cell{
				{Row: 2, Col: 0, Text: "beta"},
				{Row: 2, Col: 1, Text: itoa(200 + version)},
			},
		},
	}
}

// mockFootnoteBlocks returns footnotes with anchors pointing at layout blocks.
func mockFootnoteBlocks(docID string, version int) []Block {
	return []Block{
		{
			ID: docID + "-fn-1", Page: 1, Type: BlockFootnote, Version: version,
			Text: "脚注一：解释左栏第二段 v" + itoa(version),
			BBox: BBox{X: 48, Y: 640, W: 225, H: 60}, ColumnID: docID + "-p1-c1",
			Refs: []Ref{{
				BlockID:    docID + "-b-l2",
				Kind:       "footnote-anchor",
				SourceBBox: BBox{X: 260, Y: 260, W: 10, H: 10},
				TargetBBox: BBox{X: 250, Y: 262, W: 10, H: 10},
			}},
		},
		{
			ID: docID + "-fn-2", Page: 1, Type: BlockFootnote, Version: version,
			Text: "脚注二：解释右栏 v" + itoa(version),
			BBox: BBox{X: 318, Y: 640, W: 225, H: 60}, ColumnID: docID + "-p1-c2",
			Refs: []Ref{{
				BlockID:    docID + "-b-r2",
				Kind:       "footnote-anchor",
				SourceBBox: BBox{X: 530, Y: 260, W: 10, H: 10},
				TargetBBox: BBox{X: 520, Y: 262, W: 10, H: 10},
			}},
		},
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
