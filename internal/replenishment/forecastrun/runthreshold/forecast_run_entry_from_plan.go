package runthreshold

import (
	allocationplan "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/plan"
)

func SummarizeGlobalAllocationPlansForEntry(items []*allocationplan.GlobalAllocationPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveForecastRunEntriesFromPlan(items []*allocationplan.GlobalAllocationPlan) []*ForecastRunEntry {
	out := []*ForecastRunEntry{}
	for _, item := range items {
		derived := NewForecastRunEntry(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateForecastRunEntry(item *ForecastRunEntry) string {
	return allocationplan.NormalizeGlobalAllocationPlanCode(item.Code)
}
