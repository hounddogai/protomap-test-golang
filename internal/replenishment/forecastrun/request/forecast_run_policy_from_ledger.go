package request

import (
	allocationentry "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/entry"
)

func SummarizeAllocationLedgersForPolicy(items []*allocationentry.AllocationLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveForecastRunPoliciesFromLedger(items []*allocationentry.AllocationLedger) []*ForecastRunPolicy {
	out := []*ForecastRunPolicy{}
	for _, item := range items {
		derived := NewForecastRunPolicy(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeForecastRunPolicy(item *ForecastRunPolicy) string {
	return allocationentry.ClassifyAllocationPolicy(item.ProjectedTotal())
}
