package review

import (
	forecastrunpreference "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/preference"
)

func SummarizeDefaultForecastRunBudgetsForEstimate(items []*forecastrunpreference.DefaultForecastRunBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveAllocationEstimatesFromBudget(items []*forecastrunpreference.DefaultForecastRunBudget) []*AllocationEstimate {
	out := []*AllocationEstimate{}
	for _, item := range items {
		derived := NewAllocationEstimate(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileAllocationEstimate(item *AllocationEstimate) string {
	return forecastrunpreference.NormalizeDefaultForecastRunReservationCode(item.Code)
}
