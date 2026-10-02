package allocation

import (
	allocationreview "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/review"
)

func SummarizeAllocationEstimatesForAllocation(items []*allocationreview.AllocationEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveSafetyStockAllocationsFromEstimate(items []*allocationreview.AllocationEstimate) []*SafetyStockAllocation {
	out := []*SafetyStockAllocation{}
	for _, item := range items {
		derived := NewSafetyStockAllocation(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeSafetyStockAllocation(item *SafetyStockAllocation) string {
	return allocationreview.NormalizeAllocationReviewCode(item.Code)
}
