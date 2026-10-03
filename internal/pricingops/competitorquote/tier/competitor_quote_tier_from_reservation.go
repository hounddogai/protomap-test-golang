package tier

import (
	competitorquotepreference "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/preference"
)

func SummarizeCompetitorQuoteReservationsForTier(items []*competitorquotepreference.CompetitorQuoteReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCompetitorQuoteTiersFromReservation(items []*competitorquotepreference.CompetitorQuoteReservation) []*CompetitorQuoteTier {
	out := []*CompetitorQuoteTier{}
	for _, item := range items {
		derived := NewCompetitorQuoteTier(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateCompetitorQuoteTier(item *CompetitorQuoteTier) string {
	return competitorquotepreference.CompetitorQuoteMetricBucket(item.MeasuredValue())
}
