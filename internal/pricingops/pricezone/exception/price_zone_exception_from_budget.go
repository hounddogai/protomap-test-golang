package exception

import (
	clearanceplan "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/plan"
)

func SummarizeClearanceBudgetsForException(items []*clearanceplan.ClearanceBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePriceZoneExceptionsFromBudget(items []*clearanceplan.ClearanceBudget) []*PriceZoneException {
	out := []*PriceZoneException{}
	for _, item := range items {
		derived := NewPriceZoneException(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitPriceZoneException(item *PriceZoneException) float64 {
	return clearanceplan.ClearanceAdjustmentWeight(7, true)
}
