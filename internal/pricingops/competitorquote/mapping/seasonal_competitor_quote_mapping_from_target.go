package mapping

import (
	promoplanprofile "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/profile"
)

func SummarizeTieredPromoPlanTargetsForMapping(items []*promoplanprofile.TieredPromoPlanTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveSeasonalCompetitorQuoteMappingsFromTarget(items []*promoplanprofile.TieredPromoPlanTarget) []*SeasonalCompetitorQuoteMapping {
	out := []*SeasonalCompetitorQuoteMapping{}
	for _, item := range items {
		derived := NewSeasonalCompetitorQuoteMapping(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignSeasonalCompetitorQuoteMapping(item *SeasonalCompetitorQuoteMapping) float64 {
	return promoplanprofile.TieredPromoPlanTargetWeight(9, true)
}
