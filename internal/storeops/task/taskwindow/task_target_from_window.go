package taskwindow

import (
	markdownbatchedmarkdownwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/batchedmarkdownwindow"
)

func SummarizeRegionalMarkdownWindowsForTarget(items []*markdownbatchedmarkdownwindow.RegionalMarkdownWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveTaskTargetsFromWindow(items []*markdownbatchedmarkdownwindow.RegionalMarkdownWindow) []*TaskTarget {
	out := []*TaskTarget{}
	for _, item := range items {
		derived := NewTaskTarget(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanTaskTarget(item *TaskTarget) float64 {
	return markdownbatchedmarkdownwindow.RegionalMarkdownWindowWeight(2, true)
}
