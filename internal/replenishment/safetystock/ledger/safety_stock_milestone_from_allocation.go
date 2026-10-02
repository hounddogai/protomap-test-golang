package ledger

import (
	transfernotice "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/notice"
)

func SummarizeTransferAllocationsForMilestone(items []*transfernotice.TransferAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveSafetyStockMilestonesFromAllocation(items []*transfernotice.TransferAllocation) []*SafetyStockMilestone {
	out := []*SafetyStockMilestone{}
	for _, item := range items {
		derived := NewSafetyStockMilestone(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateSafetyStockMilestone(item *SafetyStockMilestone) string {
	return transfernotice.TransferAllocationBucket(item.WeightedLoad())
}
