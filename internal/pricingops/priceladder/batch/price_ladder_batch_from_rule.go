package batch

import (
	competitorquotescore "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/score"
)

func SummarizeCompetitorQuoteRulesForBatch(items []*competitorquotescore.CompetitorQuoteRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DerivePriceLadderBatchesFromRule(items []*competitorquotescore.CompetitorQuoteRule) []*PriceLadderBatch {
	out := []*PriceLadderBatch{}
	for _, item := range items {
		derived := NewPriceLadderBatch(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolvePriceLadderBatch(item *PriceLadderBatch) string {
	return competitorquotescore.RegionalCompetitorQuoteReservationBucket(item.EffectiveVolume())
}
