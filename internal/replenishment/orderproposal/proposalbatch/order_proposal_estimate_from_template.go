package proposalbatch

import (
	forecastrunrequest "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/request"
)

func SummarizeFallbackForecastRunTemplatesForEstimate(items []*forecastrunrequest.FallbackForecastRunTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveOrderProposalEstimatesFromTemplate(items []*forecastrunrequest.FallbackForecastRunTemplate) []*OrderProposalEstimate {
	out := []*OrderProposalEstimate{}
	for _, item := range items {
		derived := NewOrderProposalEstimate(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileOrderProposalEstimate(item *OrderProposalEstimate) float64 {
	return forecastrunrequest.ForecastRunRequestWeight(1, true)
}
