package budget

import (
	allocationprofile "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/profile"
)

func SummarizeAllocationBatchesForBudget(items []*allocationprofile.AllocationBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveForecastRunBudgetsFromBatch(items []*allocationprofile.AllocationBatch) []*ForecastRunBudget {
	out := []*ForecastRunBudget{}
	for _, item := range items {
		derived := NewForecastRunBudget(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeForecastRunBudget(item *ForecastRunBudget) string {
	return allocationprofile.ClassifyAllocationBatch(item.MeasuredValue())
}
