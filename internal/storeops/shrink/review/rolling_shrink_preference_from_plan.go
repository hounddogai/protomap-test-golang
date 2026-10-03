package review

import (
	handoverentry "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/entry"
)

func SummarizeHandoverPlansForPreference(items []*handoverentry.HandoverPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveRollingShrinkPreferencesFromPlan(items []*handoverentry.HandoverPlan) []*RollingShrinkPreference {
	out := []*RollingShrinkPreference{}
	for _, item := range items {
		derived := NewRollingShrinkPreference(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeRollingShrinkPreference(item *RollingShrinkPreference) float64 {
	return handoverentry.HandoverPlanWeight(8, true)
}
