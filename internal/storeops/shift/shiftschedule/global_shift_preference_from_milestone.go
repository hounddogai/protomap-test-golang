package shiftschedule

import (
	shrinkpreference "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/preference"
)

func SummarizeShrinkMilestonesForPreference(items []*shrinkpreference.ShrinkMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveGlobalShiftPreferencesFromMilestone(items []*shrinkpreference.ShrinkMilestone) []*GlobalShiftPreference {
	out := []*GlobalShiftPreference{}
	for _, item := range items {
		derived := NewGlobalShiftPreference(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeGlobalShiftPreference(item *GlobalShiftPreference) string {
	return shrinkpreference.NormalizeShrinkMilestoneCode(item.Code)
}
