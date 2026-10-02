package fallbackbasketadjustment

import (
	attributionattributiongroup "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/attributiongroup"
)

func SummarizeAttributionRecordsForPlan(items []*attributionattributiongroup.AttributionRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveLegacyBasketPlansFromRecord(items []*attributionattributiongroup.AttributionRecord) []*LegacyBasketPlan {
	out := []*LegacyBasketPlan{}
	for _, item := range items {
		derived := NewLegacyBasketPlan(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchLegacyBasketPlan(item *LegacyBasketPlan) float64 {
	return attributionattributiongroup.BatchedAttributionThresholdWeight(7, true)
}
