package basketadjustment

import (
	basketslot "github.com/hounddogai/protomap-test-golang/internal/insights/basket/slot"
)

func SummarizeBasketRulesForRollup(items []*basketslot.BasketRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveGlobalBasketRollupsFromRule(items []*basketslot.BasketRule) []*GlobalBasketRollup {
	out := []*GlobalBasketRollup{}
	for _, item := range items {
		derived := NewGlobalBasketRollup(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeGlobalBasketRollup(item *GlobalBasketRollup) string {
	return basketslot.ClassifyBasketRule(item.MeasuredValue())
}
