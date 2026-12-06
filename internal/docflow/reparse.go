package docflow

// Reparse re-runs extraction without touching human-confirmed blocks.
// Cross-page table groups keep their table id, and locked metadata stays.
func (s *Service) Reparse(token, id, source string) (*Document, error) {
	actor, err := s.checkPermission(token, "reparse")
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
	if doc.Stage == StageLayout {
		return nil, errConflict("尚无提取结果，无法重解析")
	}

	doc.AnalysisVersion++
	nextVersion := doc.AnalysisVersion

	// Rebuild every family from the mock, then discard fresh versions of
	// blocks the user has already confirmed.
	fresh := map[string]Block{}
	for _, kind := range []BlockType{BlockLayout, BlockTable, BlockFootnote} {
		for _, block := range extract(doc, kind, nextVersion) {
			fresh[block.ID] = block
		}
	}

	replaced := 0
	retained := 0
	merged := make([]Block, 0, len(doc.Blocks))
	for _, block := range doc.Blocks {
		if _, ok := doc.Confirmed[block.ID]; ok {
			merged = append(merged, block)
			retained++
			continue
		}
		if updated, ok := fresh[block.ID]; ok {
			// Preserve the human-linked cross-page table identity.
			if block.TableID != "" {
				updated.TableID = block.TableID
			}
			merged = append(merged, updated)
			replaced++
		} else {
			block.Version = nextVersion
			merged = append(merged, block)
		}
	}
	doc.Blocks = merged
	assignReadingOrder(doc.Blocks)

	// A locked document keeps the lock snapshot: stage, analysis version
	// recorded at lock time, image and result locations remain untouched
	// inside LockResult even though the live version advanced.
	doc.UpdatedAt = s.now()
	doc.History = append(doc.History, Event{At: doc.UpdatedAt, Actor: actor,
		Action:  "reparse",
		Detail:  "replaced=" + itoa(replaced) + " retained=" + itoa(retained),
		Version: nextVersion})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// Confirm marks a block so later reparse runs keep it unchanged.
func (s *Service) Confirm(token, id, source, blockID string) (*Document, error) {
	actor, err := s.checkPermission(token, "confirm")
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
	if doc.Stage != StageMerge && doc.Stage != StageReview && doc.Stage != StageLocked {
		return nil, errConflict("当前阶段 " + string(doc.Stage) + " 不能确认区块")
	}
	index := -1
	for i := range doc.Blocks {
		if doc.Blocks[i].ID == blockID {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, errNotFound("区块不存在: " + blockID)
	}
	doc.Confirmed[blockID] = Confirm{
		At:      s.now(),
		By:      actor,
		Version: doc.Blocks[index].Version,
	}
	doc.UpdatedAt = s.now()
	doc.History = append(doc.History, Event{At: doc.UpdatedAt, Actor: actor,
		Action: "confirm", Detail: blockID, Version: doc.AnalysisVersion})
	if err := s.store.Put(doc); err != nil {
		return nil, err
	}
	return doc, nil
}
