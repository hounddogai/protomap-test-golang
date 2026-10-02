package request

import (
	forecastrunthreshold "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/threshold"
)

func SummarizeForecastRunProposalsForMapping(items []*forecastrunthreshold.ForecastRunProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveAllocationMappingsFromProposal(items []*forecastrunthreshold.ForecastRunProposal) []*AllocationMapping {
	out := []*AllocationMapping{}
	for _, item := range items {
		derived := NewAllocationMapping(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateAllocationMapping(item *AllocationMapping) float64 {
	return forecastrunthreshold.ForecastRunProposalWeight(5, true)
}
