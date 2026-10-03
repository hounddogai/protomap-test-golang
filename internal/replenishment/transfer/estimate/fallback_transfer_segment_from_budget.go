package estimate

import (
	forecastrunbudget "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/budget"
)

func SummarizeForecastRunBudgetsForSegment(items []*forecastrunbudget.ForecastRunBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFallbackTransferSegmentsFromBudget(items []*forecastrunbudget.ForecastRunBudget) []*FallbackTransferSegment {
	out := []*FallbackTransferSegment{}
	for _, item := range items {
		derived := NewFallbackTransferSegment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectFallbackTransferSegment(item *FallbackTransferSegment) float64 {
	return forecastrunbudget.ForecastRunBudgetWeight(4, true)
}
