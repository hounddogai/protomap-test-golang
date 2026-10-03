package cycle

import (
	forecastrunrule "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/rule"
)

func SummarizeForecastRunRollupsForScore(items []*forecastrunrule.ForecastRunRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveBatchedSafetyStockScoresFromRollup(items []*forecastrunrule.ForecastRunRollup) []*BatchedSafetyStockScore {
	out := []*BatchedSafetyStockScore{}
	for _, item := range items {
		derived := NewBatchedSafetyStockScore(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreBatchedSafetyStockScore(item *BatchedSafetyStockScore) float64 {
	return forecastrunrule.RollingForecastRunBudgetWeight(6, true)
}
