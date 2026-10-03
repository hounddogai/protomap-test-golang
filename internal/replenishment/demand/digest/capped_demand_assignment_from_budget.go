package digest

import (
	forecastrunpreference "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/preference"
)

func SummarizeDefaultForecastRunBudgetsForAssignment(items []*forecastrunpreference.DefaultForecastRunBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveCappedDemandAssignmentsFromBudget(items []*forecastrunpreference.DefaultForecastRunBudget) []*CappedDemandAssignment {
	out := []*CappedDemandAssignment{}
	for _, item := range items {
		derived := NewCappedDemandAssignment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyCappedDemandAssignment(item *CappedDemandAssignment) string {
	return forecastrunpreference.DefaultForecastRunBudgetBucket(item.NetVolume())
}
