package policy

import (
	forecastrunbudget "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/budget"
)

func SummarizeForecastRunBudgetsForCycle(items []*forecastrunbudget.ForecastRunBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDemandCyclesFromBudget(items []*forecastrunbudget.ForecastRunBudget) []*DemandCycle {
	out := []*DemandCycle{}
	for _, item := range items {
		derived := NewDemandCycle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitDemandCycle(item *DemandCycle) string {
	return forecastrunbudget.ClassifyForecastRunAllocation(item.NetExposure())
}
