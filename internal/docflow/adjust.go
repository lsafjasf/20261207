package docflow

import "fmt"

// ReorderColumns changes the left-to-right column order on one page. Block
// geometry and every reference coordinate move with their column, so the
// reading order and citation positions stay consistent.
func (s *Service) ReorderColumns(token, id, source string, page int, order []string) (*Document, error) {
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
	if doc.Stage != StageMerge && doc.Stage != StageReview {
		return nil, errConflict("仅 merge/review 阶段可调整分栏，当前为 " + string(doc.Stage))
	}

	idxByID := map[string]int{}
	pageCols := []Column{}
	for i, col := range doc.Columns {
		if col.Page == page {
			pageCols = append(pageCols, col)
			idxByID[col.ID] = i
		}
	}
	if len(pageCols) < 2 {
		return nil, errValidation(fmt.Sprintf("第 %d 页没有多个分栏可调整", page))
	}
	if len(order) != len(pageCols) {
		return nil, errValidation("分栏顺序必须列出该页全部分栏")
	}
	seen := map[string]bool{}
	for _, id := range order {
		if _, ok := idxByID[id]; !ok {
			return nil, errValidation("分栏不属于该页: " + id)
		}
		if seen[id] {
			return nil, errValidation("分栏重复: " + id)
		}
		seen[id] = true
	}

	// Geometry stays in physical left-to-right slots; each requested id
	// takes over the slot that previously held another column.
	slotBBoxes := make([]BBox, len(pageCols))
	for i, col := range pageCols {
		slotBBoxes[i] = col.BBox
	}
	deltaByColumn := map[string]BBox{}
	for slot, colID := range order {
		global := idxByID[colID]
		old := doc.Columns[global].BBox
		next := slotBBoxes[slot]
		deltaByColumn[colID] = BBox{X: next.X - old.X, Y: next.Y - old.Y,
			W: next.W - old.W, H: next.H - old.H}
		doc.Columns[global].BBox = next
	}

	for i := range doc.Blocks {
		block := &doc.Blocks[i]
		if block.Page != page {
			continue
		}
		if delta, ok := deltaByColumn[block.ColumnID]; ok {
			block.BBox = shift(block.BBox, delta)
		}
		for refIdx := range block.Refs {
			targetColumn := ""
			for _, target := range doc.Blocks {
				if target.ID == block.Refs[refIdx].BlockID {
					targetColumn = target.ColumnID
					break
				}
			}
			if targetDelta, ok := deltaByColumn[targetColumn]; ok {
				block.Refs[refIdx].TargetBBox = shift(block.Refs[refIdx].TargetBBox, targetDelta)
				block.Refs[refIdx].SourceBBox = shift(block.Refs[refIdx].SourceBBox, targetDelta)
			}
		}
	}
	assignReadingOrder(doc.Blocks)
	doc.UpdatedAt = s.now()
	doc.History = append(doc.History, Event{At: doc.UpdatedAt, Actor: actor,
		Action: "reorder-columns", Detail: fmt.Sprintf("page=%d", page),
		Version: doc.AnalysisVersion})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// LinkTable associates two table parts across pages under one table id.
func (s *Service) LinkTable(token, id, source, firstID, secondID string) (*Document, error) {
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
	if doc.Stage != StageMerge && doc.Stage != StageReview {
		return nil, errConflict("仅 merge/review 阶段可调整表格，当前为 " + string(doc.Stage))
	}
	first, second := -1, -1
	for i := range doc.Blocks {
		switch doc.Blocks[i].ID {
		case firstID:
			first = i
		case secondID:
			second = i
		}
	}
	if first < 0 || second < 0 {
		return nil, errNotFound("表格区块不存在")
	}
	if doc.Blocks[first].Type != BlockTable || doc.Blocks[second].Type != BlockTable {
		return nil, errValidation("两个区块都必须是表格")
	}
	if doc.Blocks[first].Page == doc.Blocks[second].Page {
		return nil, errValidation("跨页表格必须位于不同页")
	}
	tableID := doc.Blocks[first].TableID
	if tableID == "" {
		tableID = doc.ID + "-tbl-" + newID()
	}
	doc.Blocks[first].TableID = tableID
	doc.Blocks[second].TableID = tableID
	doc.UpdatedAt = s.now()
	doc.History = append(doc.History, Event{At: doc.UpdatedAt, Actor: actor,
		Action: "link-table", Detail: tableID, Version: doc.AnalysisVersion})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// Lock freezes the result while preserving old lock/result/image/version
// values in the persisted LockResult snapshot.
func (s *Service) Lock(token, id, source string) (*Document, error) {
	actor, err := s.checkPermission(token, "lock")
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
	if doc.Stage != StageReview {
		return nil, errConflict("仅 review 阶段可锁定，当前为 " + string(doc.Stage))
	}
	doc.Stage = StageLocked
	doc.Locked = &LockResult{
		At:              s.now(),
		By:              actor,
		AnalysisVersion: doc.AnalysisVersion,
		ImageLocation:   doc.ImageLocation,
		ResultLocation:  doc.ResultLocation,
		BlockCount:      len(doc.Blocks),
	}
	doc.UpdatedAt = s.now()
	doc.History = append(doc.History, Event{At: doc.UpdatedAt, Actor: actor,
		Action: "lock", Version: doc.AnalysisVersion})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func shift(b, delta BBox) BBox {
	return BBox{X: b.X + delta.X, Y: b.Y + delta.Y,
		W: b.W + delta.W, H: b.H + delta.H}
}
