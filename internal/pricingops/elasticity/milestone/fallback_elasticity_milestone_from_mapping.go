package milestone

import (
	pricezoneentry "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/entry"
)

func SummarizePriceZoneMappingsForMilestone(items []*pricezoneentry.PriceZoneMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveFallbackElasticityMilestonesFromMapping(items []*pricezoneentry.PriceZoneMapping) []*FallbackElasticityMilestone {
	out := []*FallbackElasticityMilestone{}
	for _, item := range items {
		derived := NewFallbackElasticityMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeFallbackElasticityMilestone(item *FallbackElasticityMilestone) float64 {
	return pricezoneentry.LegacyPriceZoneSegmentWeight(5, true)
}
