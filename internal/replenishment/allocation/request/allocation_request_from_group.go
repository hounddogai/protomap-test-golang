package request

import (
	safetystockestimate "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/estimate"
)

func SummarizeSafetyStockGroupsForRequest(items []*safetystockestimate.SafetyStockGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveAllocationRequestsFromGroup(items []*safetystockestimate.SafetyStockGroup) []*AllocationRequest {
	out := []*AllocationRequest{}
	for _, item := range items {
		derived := NewAllocationRequest(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeAllocationRequest(item *AllocationRequest) string {
	return safetystockestimate.SafetyStockAdjustmentBucket(item.MeasuredValue())
}
