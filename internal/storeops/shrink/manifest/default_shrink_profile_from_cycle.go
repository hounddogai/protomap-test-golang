package manifest

import (
	taskassignment "github.com/hounddogai/protomap-test-golang/internal/storeops/task/assignment"
)

func SummarizeTaskCyclesForProfile(items []*taskassignment.TaskCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveDefaultShrinkProfilesFromCycle(items []*taskassignment.TaskCycle) []*DefaultShrinkProfile {
	out := []*DefaultShrinkProfile{}
	for _, item := range items {
		derived := NewDefaultShrinkProfile(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleDefaultShrinkProfile(item *DefaultShrinkProfile) string {
	return taskassignment.SeasonalTaskSegmentBucket(item.AdjustedValue())
}
