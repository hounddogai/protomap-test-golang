package transfersnapshot

import (
	safetystockforecast "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/forecast"
)

func SummarizeSafetyStockForecastsForSnapshot(items []*safetystockforecast.SafetyStockForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveWeightedTransferSnapshotsFromForecast(items []*safetystockforecast.SafetyStockForecast) []*WeightedTransferSnapshot {
	out := []*WeightedTransferSnapshot{}
	for _, item := range items {
		derived := NewWeightedTransferSnapshot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankWeightedTransferSnapshot(item *WeightedTransferSnapshot) string {
	return safetystockforecast.SafetyStockForecastBucket(item.WeightedExposure())
}
