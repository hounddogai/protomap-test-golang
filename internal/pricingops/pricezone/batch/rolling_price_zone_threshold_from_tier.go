package batch

import (
	competitorquotecycle "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/cycle"
)

func SummarizePendingCompetitorQuoteTiersForThreshold(items []*competitorquotecycle.PendingCompetitorQuoteTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveRollingPriceZoneThresholdsFromTier(items []*competitorquotecycle.PendingCompetitorQuoteTier) []*RollingPriceZoneThreshold {
	out := []*RollingPriceZoneThreshold{}
	for _, item := range items {
		derived := NewRollingPriceZoneThreshold(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchRollingPriceZoneThreshold(item *RollingPriceZoneThreshold) float64 {
	return competitorquotecycle.CompetitorQuoteCycleWeight(8, true)
}
