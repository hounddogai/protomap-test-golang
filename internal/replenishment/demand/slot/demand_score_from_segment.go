package slot

import (
	allocationentry "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/entry"
)

func SummarizeAllocationSegmentsForScore(items []*allocationentry.AllocationSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveDemandScoresFromSegment(items []*allocationentry.AllocationSegment) []*DemandScore {
	out := []*DemandScore{}
	for _, item := range items {
		derived := NewDemandScore(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveDemandScore(item *DemandScore) string {
	return allocationentry.ClassifyAllocationEntry(item.MeasuredValue())
}
