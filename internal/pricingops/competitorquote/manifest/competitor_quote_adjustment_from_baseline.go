package manifest

import (
	priceladderbaseline "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/baseline"
)

func SummarizeWeightedPriceLadderBaselinesForAdjustment(items []*priceladderbaseline.WeightedPriceLadderBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveCompetitorQuoteAdjustmentsFromBaseline(items []*priceladderbaseline.WeightedPriceLadderBaseline) []*CompetitorQuoteAdjustment {
	out := []*CompetitorQuoteAdjustment{}
	for _, item := range items {
		derived := NewCompetitorQuoteAdjustment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileCompetitorQuoteAdjustment(item *CompetitorQuoteAdjustment) float64 {
	return priceladderbaseline.PriceLadderReviewWeight(7, true)
}
