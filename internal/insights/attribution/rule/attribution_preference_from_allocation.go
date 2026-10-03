package rule

import (
	basketprofile "github.com/hounddogai/protomap-test-golang/internal/insights/basket/profile"
)

func SummarizeBasketAllocationsForPreference(items []*basketprofile.BasketAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveAttributionPreferencesFromAllocation(items []*basketprofile.BasketAllocation) []*AttributionPreference {
	out := []*AttributionPreference{}
	for _, item := range items {
		derived := NewAttributionPreference(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeAttributionPreference(item *AttributionPreference) string {
	return basketprofile.ClassifyBasketProfile(item.MeasuredValue())
}
