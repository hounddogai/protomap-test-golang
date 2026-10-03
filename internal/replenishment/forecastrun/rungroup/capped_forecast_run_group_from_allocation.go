package rungroup

import (
	safetystockallocation "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/allocation"
)

func SummarizeSafetyStockAllocationsForGroup(items []*safetystockallocation.SafetyStockAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveCappedForecastRunGroupsFromAllocation(items []*safetystockallocation.SafetyStockAllocation) []*CappedForecastRunGroup {
	out := []*CappedForecastRunGroup{}
	for _, item := range items {
		derived := NewCappedForecastRunGroup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanCappedForecastRunGroup(item *CappedForecastRunGroup) string {
	return safetystockallocation.NormalizeSafetyStockAllocationCode(item.Code)
}
