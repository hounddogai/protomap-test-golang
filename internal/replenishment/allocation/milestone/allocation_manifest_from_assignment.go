package milestone

import (
	allocationprofile "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/profile"
)

func SummarizeAllocationAssignmentsForManifest(items []*allocationprofile.AllocationAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveAllocationManifestsFromAssignment(items []*allocationprofile.AllocationAssignment) []*AllocationManifest {
	out := []*AllocationManifest{}
	for _, item := range items {
		derived := NewAllocationManifest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectAllocationManifest(item *AllocationManifest) string {
	return allocationprofile.ClassifyAllocationCycle(item.MeasuredValue())
}
