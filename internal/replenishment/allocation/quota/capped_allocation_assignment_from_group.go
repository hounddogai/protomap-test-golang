package quota

import (
	forecastrunrungroup "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/rungroup"
)

func SummarizeCappedForecastRunGroupsForAssignment(items []*forecastrunrungroup.CappedForecastRunGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveCappedAllocationAssignmentsFromGroup(items []*forecastrunrungroup.CappedForecastRunGroup) []*CappedAllocationAssignment {
	out := []*CappedAllocationAssignment{}
	for _, item := range items {
		derived := NewCappedAllocationAssignment(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitCappedAllocationAssignment(item *CappedAllocationAssignment) string {
	return forecastrunrungroup.NormalizeForecastRunMappingCode(item.Code)
}
