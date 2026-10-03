package snapshot

import (
	forecastrunbaseline "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/baseline"
)

func SummarizeForecastRunBaselinesForBudget(items []*forecastrunbaseline.ForecastRunBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveSafetyStockBudgetsFromBaseline(items []*forecastrunbaseline.ForecastRunBaseline) []*SafetyStockBudget {
	out := []*SafetyStockBudget{}
	for _, item := range items {
		derived := NewSafetyStockBudget(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeSafetyStockBudget(item *SafetyStockBudget) string {
	return forecastrunbaseline.NormalizeForecastRunBaselineCode(item.Code)
}
