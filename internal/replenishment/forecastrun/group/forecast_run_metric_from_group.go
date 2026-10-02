package group

import (
	transfertier "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/tier"
)

func SummarizeTransferGroupsForMetric(items []*transfertier.TransferGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveForecastRunMetricsFromGroup(items []*transfertier.TransferGroup) []*ForecastRunMetric {
	out := []*ForecastRunMetric{}
	for _, item := range items {
		derived := NewForecastRunMetric(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceForecastRunMetric(item *ForecastRunMetric) float64 {
	return transfertier.TransferSegmentWeight(3, true)
}
