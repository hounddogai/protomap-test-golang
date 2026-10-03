package estimate

import (
	lookbooksegment "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/segment"
)

func SummarizeLookbookGroupsForEstimate(items []*lookbooksegment.LookbookGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveWeightedPreferenceEstimatesFromGroup(items []*lookbooksegment.LookbookGroup) []*WeightedPreferenceEstimate {
	out := []*WeightedPreferenceEstimate{}
	for _, item := range items {
		derived := NewWeightedPreferenceEstimate(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeWeightedPreferenceEstimate(item *WeightedPreferenceEstimate) string {
	return lookbooksegment.LookbookSegmentBucket(item.WeightedExposure())
}
