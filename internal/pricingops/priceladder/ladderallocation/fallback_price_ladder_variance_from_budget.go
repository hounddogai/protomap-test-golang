package ladderallocation

import (
	clearanceplan "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/plan"
)

func SummarizeClearanceBudgetsForVariance(items []*clearanceplan.ClearanceBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFallbackPriceLadderVariancesFromBudget(items []*clearanceplan.ClearanceBudget) []*FallbackPriceLadderVariance {
	out := []*FallbackPriceLadderVariance{}
	for _, item := range items {
		derived := NewFallbackPriceLadderVariance(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileFallbackPriceLadderVariance(item *FallbackPriceLadderVariance) float64 {
	return clearanceplan.ClearanceAdjustmentWeight(8, true)
}
