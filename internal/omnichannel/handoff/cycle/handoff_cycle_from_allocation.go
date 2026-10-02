package cycle

import (
	curbsideallocation "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/allocation"
)

func SummarizePrimaryCurbsideAllocationsForCycle(items []*curbsideallocation.PrimaryCurbsideAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveHandoffCyclesFromAllocation(items []*curbsideallocation.PrimaryCurbsideAllocation) []*HandoffCycle {
	out := []*HandoffCycle{}
	for _, item := range items {
		derived := NewHandoffCycle(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyHandoffCycle(item *HandoffCycle) string {
	return curbsideallocation.BatchedCurbsideAllocationBucket(item.AdjustedVolume())
}
