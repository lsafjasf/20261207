package docflow

import "sort"

// extract produces blocks for one element family. Layout, tables and
// footnotes are extracted independently and only joined during merge.
func extract(doc *Document, kind BlockType, version int) []Block {
	switch kind {
	case BlockLayout:
		return mockLayoutBlocks(doc.ID, version)
	case BlockTable:
		return mockTableBlocks(doc.ID, version)
	case BlockFootnote:
		return mockFootnoteBlocks(doc.ID, version)
	}
	return nil
}

// Extract runs one extraction family at the layout/extract stage.
func (s *Service) Extract(token, id, source string, kind BlockType) (*Document, error) {
	actor, err := s.checkPermission(token, "write")
	if err != nil {
		return nil, err
	}
	doc, err := s.requireDoc(id)
	if err != nil {
		return nil, err
	}
	if err := checkSource(source, doc); err != nil {
		return nil, err
	}
	if doc.Stage != StageLayout && doc.Stage != StageExtract {
		return nil, errConflict("当前阶段 " + string(doc.Stage) + " 不允许提取")
	}
	if kind != BlockLayout && kind != BlockTable && kind != BlockFootnote {
		return nil, errValidation("未知提取类型")
	}
	family := extract(doc, kind, doc.AnalysisVersion)
	kept := doc.Blocks[:0]
	for _, block := range doc.Blocks {
		if block.Type != kind {
			kept = append(kept, block)
		}
	}
	doc.Blocks = append(kept, family...)
	assignReadingOrder(doc.Blocks)
	doc.Stage = StageExtract
	doc.UpdatedAt = s.now()
	doc.History = append(doc.History, Event{At: doc.UpdatedAt, Actor: actor,
		Action: "extract", Detail: string(kind), Version: doc.AnalysisVersion})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// Merge requires all three families and moves to the merge stage.
func (s *Service) Merge(token, id, source string) (*Document, error) {
	actor, err := s.checkPermission(token, "write")
	if err != nil {
		return nil, err
	}
	doc, err := s.requireDoc(id)
	if err != nil {
		return nil, err
	}
	if err := checkSource(source, doc); err != nil {
		return nil, err
	}
	if doc.Stage != StageExtract {
		return nil, errConflict("仅 extract 阶段可合并，当前为 " + string(doc.Stage))
	}
	seen := map[BlockType]bool{}
	for _, block := range doc.Blocks {
		seen[block.Type] = true
	}
	for _, kind := range []BlockType{BlockLayout, BlockTable, BlockFootnote} {
		if !seen[kind] {
			return nil, errConflict("缺少提取结果: " + string(kind))
		}
	}
	assignReadingOrder(doc.Blocks)
	doc.Stage = StageMerge
	doc.UpdatedAt = s.now()
	doc.History = append(doc.History, Event{At: doc.UpdatedAt, Actor: actor,
		Action: "merge", Version: doc.AnalysisVersion})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// assignReadingOrder sorts blocks into page -> top-to-bottom -> column order.
func assignReadingOrder(blocks []Block) {
	sort.SliceStable(blocks, func(i, j int) bool {
		a, b := blocks[i], blocks[j]
		if a.Page != b.Page {
			return a.Page < b.Page
		}
		ay := a.BBox.Y + a.BBox.H/2
		by := b.BBox.Y + b.BBox.H/2
		// Blocks whose vertical spans overlap are read column by column.
		if verticalOverlap(a.BBox, b.BBox) && a.BBox.X != b.BBox.X {
			return a.BBox.X < b.BBox.X
		}
		if ay != by {
			return ay < by
		}
		return a.ID < b.ID
	})
	for i := range blocks {
		blocks[i].Order = i
	}
}

func verticalOverlap(a, b BBox) bool {
	return a.Y < b.Y+b.H && b.Y < a.Y+a.H
}
