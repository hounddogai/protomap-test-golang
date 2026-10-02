package preference

import (
	taskwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/task/window"
)

func SummarizeFallbackTaskLedgersForMilestone(items []*taskwindow.FallbackTaskLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveShrinkMilestonesFromLedger(items []*taskwindow.FallbackTaskLedger) []*ShrinkMilestone {
	out := []*ShrinkMilestone{}
	for _, item := range items {
		derived := NewShrinkMilestone(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeShrinkMilestone(item *ShrinkMilestone) string {
	return taskwindow.ClassifyFallbackTaskLedger(item.AdjustedLoad())
}
