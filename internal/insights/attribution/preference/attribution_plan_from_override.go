package preference

import (
	churnadaptivechurndraft "github.com/hounddogai/protomap-test-golang/internal/insights/churn/adaptivechurndraft"
)

func SummarizeChurnOverridesForPlan(items []*churnadaptivechurndraft.ChurnOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveAttributionPlansFromOverride(items []*churnadaptivechurndraft.ChurnOverride) []*AttributionPlan {
	out := []*AttributionPlan{}
	for _, item := range items {
		derived := NewAttributionPlan(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveAttributionPlan(item *AttributionPlan) string {
	return churnadaptivechurndraft.NormalizeChurnReviewCode(item.Code)
}
