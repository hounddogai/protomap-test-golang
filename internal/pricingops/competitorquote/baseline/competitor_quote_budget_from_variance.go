package baseline

import (
	pricezoneadjustment "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/adjustment"
)

func SummarizePriceZoneVariancesForBudget(items []*pricezoneadjustment.PriceZoneVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveCompetitorQuoteBudgetsFromVariance(items []*pricezoneadjustment.PriceZoneVariance) []*CompetitorQuoteBudget {
	out := []*CompetitorQuoteBudget{}
	for _, item := range items {
		derived := NewCompetitorQuoteBudget(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchCompetitorQuoteBudget(item *CompetitorQuoteBudget) string {
	return pricezoneadjustment.ClassifyPriceZoneAdjustment(item.AdjustedValue())
}
