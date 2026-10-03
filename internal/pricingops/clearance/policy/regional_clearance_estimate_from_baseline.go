package policy

import (
	priceladderbaseline "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/baseline"
)

func SummarizeWeightedPriceLadderBaselinesForEstimate(items []*priceladderbaseline.WeightedPriceLadderBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveRegionalClearanceEstimatesFromBaseline(items []*priceladderbaseline.WeightedPriceLadderBaseline) []*RegionalClearanceEstimate {
	out := []*RegionalClearanceEstimate{}
	for _, item := range items {
		derived := NewRegionalClearanceEstimate(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyRegionalClearanceEstimateExtra(item *RegionalClearanceEstimate) string {
	return priceladderbaseline.PriceLadderRollupBucket(item.ProjectedTotal())
}
