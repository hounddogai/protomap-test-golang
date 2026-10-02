package snapshot

import (
	allocationplan "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/plan"
)

func SummarizeGlobalAllocationPlansForSummary(items []*allocationplan.GlobalAllocationPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveLenientTransferSummariesFromPlan(items []*allocationplan.GlobalAllocationPlan) []*LenientTransferSummary {
	out := []*LenientTransferSummary{}
	for _, item := range items {
		derived := NewLenientTransferSummary(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleLenientTransferSummary(item *LenientTransferSummary) float64 {
	return allocationplan.AllocationForecastWeight(9, true)
}
