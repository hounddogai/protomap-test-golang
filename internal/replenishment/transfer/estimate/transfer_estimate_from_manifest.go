package estimate

import (
	allocationmilestone "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/milestone"
)

func SummarizeAllocationManifestsForEstimate(items []*allocationmilestone.AllocationManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTransferEstimatesFromManifest(items []*allocationmilestone.AllocationManifest) []*TransferEstimate {
	out := []*TransferEstimate{}
	for _, item := range items {
		derived := NewTransferEstimate(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeTransferEstimate(item *TransferEstimate) float64 {
	return allocationmilestone.DefaultAllocationPlanWeight(1, true)
}
