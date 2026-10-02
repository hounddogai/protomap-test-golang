package quota

import (
	forecastrunreservation "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/reservation"
)

func SummarizeForecastRunBundlesForMapping(items []*forecastrunreservation.ForecastRunBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveSafetyStockMappingsFromBundle(items []*forecastrunreservation.ForecastRunBundle) []*SafetyStockMapping {
	out := []*SafetyStockMapping{}
	for _, item := range items {
		derived := NewSafetyStockMapping(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeSafetyStockMapping(item *SafetyStockMapping) string {
	return forecastrunreservation.NormalizeForecastRunBundleCode(item.Code)
}
