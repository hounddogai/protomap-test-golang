package segment

import (
	elasticityforecast "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/forecast"
)

func SummarizeElasticityRequestsForSegment(items []*elasticityforecast.ElasticityRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DerivePriceZoneSegmentsFromRequest(items []*elasticityforecast.ElasticityRequest) []*PriceZoneSegment {
	out := []*PriceZoneSegment{}
	for _, item := range items {
		derived := NewPriceZoneSegment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocatePriceZoneSegment(item *PriceZoneSegment) float64 {
	return elasticityforecast.ElasticityForecastWeight(5, true)
}
