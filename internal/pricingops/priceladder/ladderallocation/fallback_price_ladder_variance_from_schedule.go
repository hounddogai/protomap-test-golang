package ladderallocation

import (
	pricezoneexception "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/exception"
)

func SummarizeLenientPriceZoneSchedulesForVariance(items []*pricezoneexception.LenientPriceZoneSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveFallbackPriceLadderVariancesFromSchedule(items []*pricezoneexception.LenientPriceZoneSchedule) []*FallbackPriceLadderVariance {
	out := []*FallbackPriceLadderVariance{}
	for _, item := range items {
		derived := NewFallbackPriceLadderVariance(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeFallbackPriceLadderVariance(item *FallbackPriceLadderVariance) float64 {
	return pricezoneexception.LenientPriceZoneScheduleWeight(9, true)
}
