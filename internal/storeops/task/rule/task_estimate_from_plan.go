package rule

import (
	handoverentry "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/entry"
)

func SummarizeHandoverPlansForEstimate(items []*handoverentry.HandoverPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveTaskEstimatesFromPlan(items []*handoverentry.HandoverPlan) []*TaskEstimate {
	out := []*TaskEstimate{}
	for _, item := range items {
		derived := NewTaskEstimate(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveTaskEstimate(item *TaskEstimate) float64 {
	return handoverentry.HandoverPlanWeight(5, true)
}
