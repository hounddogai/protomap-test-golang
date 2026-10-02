package adaptivetaskwindow

import (
	taskmilestone "github.com/hounddogai/protomap-test-golang/internal/storeops/task/milestone"
)

func SummarizeStrictTaskExceptionsForWindow(items []*taskmilestone.StrictTaskException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveFallbackTaskWindowsFromException(items []*taskmilestone.StrictTaskException) []*FallbackTaskWindow {
	out := []*FallbackTaskWindow{}
	for _, item := range items {
		derived := NewFallbackTaskWindow(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeFallbackTaskWindow(item *FallbackTaskWindow) float64 {
	return taskmilestone.StrictTaskExceptionWeight(5, true)
}
