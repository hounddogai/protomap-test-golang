package plan

import (
	allocationslot "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/slot"
)

func SummarizeAllocationSlotsForPlan(items []*allocationslot.AllocationSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveGlobalAllocationPlansFromSlot(items []*allocationslot.AllocationSlot) []*GlobalAllocationPlan {
	out := []*GlobalAllocationPlan{}
	for _, item := range items {
		derived := NewGlobalAllocationPlan(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeGlobalAllocationPlan(item *GlobalAllocationPlan) string {
	return allocationslot.ClassifyAllocationSlot(item.NetLoad())
}
