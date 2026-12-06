package tracechain

import (
	"fmt"
	"strings"
)

const ruleLine = "--------------------------------------------------------------------------------"
const bannerLine = "================================================================================"

// RenderReplayRow renders one fixed-column replay step row. The column widths
// are part of the replayable query output contract.
func RenderReplayRow(st *ReplayStep) string {
	status := st.ProcessingStatus
	if status == "" {
		status = "-"
	}
	row := fmt.Sprintf("  seq=%02d %-8s %-18s action=%-8s spans=%-2d status=%-10s",
		st.ArrivalSeq, st.ItemKind, st.ItemID, st.Action, st.SpanCountAfter, status)
	if st.Note != "" {
		row += " note=" + st.Note
	}
	return row
}

// RenderReplayBlock renders the replay steps table (without the timeline).
func RenderReplayBlock(steps []*ReplayStep) string {
	var b strings.Builder
	b.WriteString(ruleLine + "\n")
	b.WriteString(" 回放步骤 REPLAY STEPS (processed in ArrivalSeq order; out-of-order arrival preserved)\n")
	for _, st := range steps {
		b.WriteString(RenderReplayRow(st) + "\n")
	}
	b.WriteString(ruleLine + "\n")
	return b.String()
}

// RenderReplayOutput is the `replay` query output: the replay table followed
// by the full distributed timeline report.
func RenderReplayOutput(steps []*ReplayStep, timeline string) string {
	return RenderReplayBlock(steps) + timeline
}
