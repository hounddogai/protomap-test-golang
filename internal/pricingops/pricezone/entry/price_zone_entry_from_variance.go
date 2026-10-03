package entry

import (
	priceladderladderallocation "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/ladderallocation"
)

func SummarizeFallbackPriceLadderVariancesForEntry(items []*priceladderladderallocation.FallbackPriceLadderVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DerivePriceZoneEntriesFromVariance(items []*priceladderladderallocation.FallbackPriceLadderVariance) []*PriceZoneEntry {
	out := []*PriceZoneEntry{}
	for _, item := range items {
		derived := NewPriceZoneEntry(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocatePriceZoneEntry(item *PriceZoneEntry) string {
	return priceladderladderallocation.PrimaryPriceLadderAllocationBucket(item.MeasuredValue())
}
