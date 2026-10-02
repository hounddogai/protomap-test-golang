package summary

import (
	pricezonebatch "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/batch"
)

func SummarizePriceZoneBatchesForAllocation(items []*pricezonebatch.PriceZoneBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveAdaptiveClearanceAllocationsFromBatch(items []*pricezonebatch.PriceZoneBatch) []*AdaptiveClearanceAllocation {
	out := []*AdaptiveClearanceAllocation{}
	for _, item := range items {
		derived := NewAdaptiveClearanceAllocation(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeAdaptiveClearanceAllocation(item *AdaptiveClearanceAllocation) float64 {
	return pricezonebatch.PriceZoneBatchWeight(4, true)
}
