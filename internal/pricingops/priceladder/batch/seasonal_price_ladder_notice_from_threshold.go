package batch

import (
	priceladderthreshold "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/threshold"
)

func SummarizePriceLadderThresholdsForNotice(items []*priceladderthreshold.PriceLadderThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveSeasonalPriceLadderNoticesFromThreshold(items []*priceladderthreshold.PriceLadderThreshold) []*SeasonalPriceLadderNotice {
	out := []*SeasonalPriceLadderNotice{}
	for _, item := range items {
		derived := NewSeasonalPriceLadderNotice(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplySeasonalPriceLadderNotice(item *SeasonalPriceLadderNotice) float64 {
	return priceladderthreshold.PriceLadderThresholdWeight(5, true)
}
