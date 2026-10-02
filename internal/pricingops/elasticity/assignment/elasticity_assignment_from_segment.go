package assignment

import (
	pricezonesegment "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/segment"
)

func SummarizePriceZoneSegmentsForAssignment(items []*pricezonesegment.PriceZoneSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveElasticityAssignmentsFromSegment(items []*pricezonesegment.PriceZoneSegment) []*ElasticityAssignment {
	out := []*ElasticityAssignment{}
	for _, item := range items {
		derived := NewElasticityAssignment(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyElasticityAssignment(item *ElasticityAssignment) float64 {
	return pricezonesegment.PriceZoneScheduleWeight(7, true)
}
