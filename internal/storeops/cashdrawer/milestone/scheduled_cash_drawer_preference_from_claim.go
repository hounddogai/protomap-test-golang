package milestone

import (
	taskwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/task/window"
)

func SummarizeTaskClaimsForPreference(items []*taskwindow.TaskClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveScheduledCashDrawerPreferencesFromClaim(items []*taskwindow.TaskClaim) []*ScheduledCashDrawerPreference {
	out := []*ScheduledCashDrawerPreference{}
	for _, item := range items {
		derived := NewScheduledCashDrawerPreference(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyScheduledCashDrawerPreference(item *ScheduledCashDrawerPreference) string {
	return taskwindow.ClassifyTaskWindow(item.ProjectedExposure())
}
