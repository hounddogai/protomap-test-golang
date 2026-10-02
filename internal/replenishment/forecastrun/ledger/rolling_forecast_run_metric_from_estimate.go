package ledger

import (
	safetystockstockestimate "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/stockestimate"
)

func SummarizeAdaptiveSafetyStockEstimatesForMetric(items []*safetystockstockestimate.AdaptiveSafetyStockEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveRollingForecastRunMetricsFromEstimate(items []*safetystockstockestimate.AdaptiveSafetyStockEstimate) []*RollingForecastRunMetric {
	out := []*RollingForecastRunMetric{}
	for _, item := range items {
		derived := NewRollingForecastRunMetric(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignRollingForecastRunMetric(item *RollingForecastRunMetric) string {
	return safetystockstockestimate.NormalizeAdaptiveSafetyStockEstimateCode(item.Code)
}
