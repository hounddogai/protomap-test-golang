package metric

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

func DeriveOrderProposalMetricsFromEstimate(items []*safetystockstockestimate.AdaptiveSafetyStockEstimate) []*OrderProposalMetric {
	out := []*OrderProposalMetric{}
	for _, item := range items {
		derived := NewOrderProposalMetric(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyOrderProposalMetric(item *OrderProposalMetric) float64 {
	return safetystockstockestimate.AdaptiveSafetyStockEstimateWeight(6, true)
}
