package allocation

import (
	endlessaislesummary "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/summary"
)

func SummarizeEndlessAisleSummariesForAllocation(items []*endlessaislesummary.EndlessAisleSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DerivePrimaryCurbsideAllocationsFromSummary(items []*endlessaislesummary.EndlessAisleSummary) []*PrimaryCurbsideAllocation {
	out := []*PrimaryCurbsideAllocation{}
	for _, item := range items {
		derived := NewPrimaryCurbsideAllocation(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignPrimaryCurbsideAllocation(item *PrimaryCurbsideAllocation) float64 {
	return endlessaislesummary.EndlessAisleSummaryWeight(8, true)
}
