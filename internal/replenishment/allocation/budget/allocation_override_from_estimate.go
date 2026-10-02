package budget

import (
	safetystockstockestimate "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/stockestimate"
)

func SummarizeAdaptiveSafetyStockEstimatesForOverride(items []*safetystockstockestimate.AdaptiveSafetyStockEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveAllocationOverridesFromEstimate(items []*safetystockstockestimate.AdaptiveSafetyStockEstimate) []*AllocationOverride {
	out := []*AllocationOverride{}
	for _, item := range items {
		derived := NewAllocationOverride(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveAllocationOverride(item *AllocationOverride) float64 {
	return safetystockstockestimate.AdaptiveSafetyStockEstimateWeight(8, true)
}
