package cycle

import (
	allocationplan "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/plan"
)

func SummarizeAllocationForecastsForCycle(items []*allocationplan.AllocationForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveOrderProposalCyclesFromForecast(items []*allocationplan.AllocationForecast) []*OrderProposalCycle {
	out := []*OrderProposalCycle{}
	for _, item := range items {
		derived := NewOrderProposalCycle(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignOrderProposalCycle(item *OrderProposalCycle) string {
	return allocationplan.NormalizeAllocationForecastCode(item.Code)
}
