package review

import (
	safetystockcycle "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/cycle"
)

func SummarizeSafetyStockCyclesForEstimate(items []*safetystockcycle.SafetyStockCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveAllocationEstimatesFromCycle(items []*safetystockcycle.SafetyStockCycle) []*AllocationEstimate {
	out := []*AllocationEstimate{}
	for _, item := range items {
		derived := NewAllocationEstimate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectAllocationEstimate(item *AllocationEstimate) string {
	return safetystockcycle.ClassifySafetyStockCycle(item.EffectiveExposure())
}
