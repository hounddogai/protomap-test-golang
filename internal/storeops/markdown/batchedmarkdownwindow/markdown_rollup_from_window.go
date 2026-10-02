package batchedmarkdownwindow

import (
	taskwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/task/window"
)

func SummarizeTaskWindowsForRollup(items []*taskwindow.TaskWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveMarkdownRollupsFromWindow(items []*taskwindow.TaskWindow) []*MarkdownRollup {
	out := []*MarkdownRollup{}
	for _, item := range items {
		derived := NewMarkdownRollup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreMarkdownRollup(item *MarkdownRollup) string {
	return taskwindow.TaskRecordBucket(item.NetTotal())
}
