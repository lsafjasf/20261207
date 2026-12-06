package review

import (
	"fmt"
	"strings"
)

// MapAnchorAlong follows explicit mock revision mappings from the anchor's
// revision to the submission revision. It never guesses a line shift when the
// mock sample does not provide a mapping.
func MapAnchorAlong(revisions []Revision, fromRevisionID string, anchor Anchor, targetRevisionID string) (Anchor, *AnchorMapping, bool) {
	order := make(map[string]int, len(revisions))
	byID := make(map[string]Revision, len(revisions))
	for index, revision := range revisions {
		if revision.ID != "" {
			order[revision.ID] = index
			byID[revision.ID] = revision
		}
	}
	fromIndex, fromOK := order[fromRevisionID]
	toIndex, toOK := order[targetRevisionID]
	if !fromOK || !toOK || fromIndex > toIndex {
		return anchor, nil, false
	}

	current := anchor
	currentRevisionID := fromRevisionID
	var lastMapping *AnchorMapping
	for index := fromIndex + 1; index <= toIndex; index++ {
		target := revisions[index]
		var matched *AnchorMapping
		for i := range target.Mappings {
			mapping := target.Mappings[i]
			if mapping.FromRevision != currentRevisionID || mapping.ToRevision != target.ID {
				continue
			}
			if NormalizePath(mapping.OldPath) != NormalizePath(current.Path) || mapping.OldLine != current.Line {
				continue
			}
			matched = &mapping
			break
		}
		if matched == nil {
			return current, lastMapping, false
		}
		mappingCopy := *matched
		lastMapping = &mappingCopy
		current.Path = mappingCopy.NewPath
		current.Line = mappingCopy.NewLine
		current.EndLine = 0
		current.RevisionID = target.ID
		current.CommitSHA = target.CommitSHA
		current.Valid = true
		current.UpdatedAt = timeNow()
		currentRevisionID = target.ID
	}
	return current, lastMapping, true
}

func CheckStaleAnchor(revision Revision, incoming IncomingComment) (string, string, bool) {
	path := NormalizePath(incoming.Path)
	file, ok := revision.Files[incoming.Path]
	if !ok {
		file, ok = revision.Files[path]
	}
	if !ok {
		return "", "", false
	}
	lineCount := file.LineCount
	if lineCount == 0 {
		lineCount = len(file.Lines)
	}
	if incoming.Line <= 0 || incoming.Line > lineCount {
		return "line-out-of-range",
			fmt.Sprintf("line %d is outside %s (0..%d) at revision %s", incoming.Line, path, lineCount, revision.ID),
			true
	}
	if incoming.ContextLine != "" && incoming.Line <= len(file.Lines) {
		actual := file.Lines[incoming.Line-1]
		if !sameLineContext(incoming.ContextLine, actual) {
			return "context-mismatch",
				fmt.Sprintf("line %d context no longer matches current content at revision %s", incoming.Line, revision.ID),
				true
		}
	}
	return "", "", false
}

func anchorHistoryKey(comment *Comment, path string, line int, revisionID, reason, submissionID string) string {
	return DeterministicID("ah", comment.ID, NormalizePath(path), fmt.Sprintf("%d", line), revisionID, reason, submissionID)
}

func actionFingerprint(commentID, actionType, assignee string) string {
	return HashPrefix(commentID, strings.ToLower(strings.TrimSpace(actionType)), NormalizeToken(assignee))
}
