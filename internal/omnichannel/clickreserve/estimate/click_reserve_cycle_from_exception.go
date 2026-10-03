package estimate

import (
	handoffexception "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/exception"
)

func SummarizeWeightedHandoffExceptionsForCycle(items []*handoffexception.WeightedHandoffException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveClickReserveCyclesFromException(items []*handoffexception.WeightedHandoffException) []*ClickReserveCycle {
	out := []*ClickReserveCycle{}
	for _, item := range items {
		derived := NewClickReserveCycle(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeClickReserveCycle(item *ClickReserveCycle) string {
	return handoffexception.NormalizeHandoffTargetCode(item.Code)
}
