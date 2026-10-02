package mapping

import (
	competitorquoterecorditem "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/recorditem"
)

func SummarizeCompetitorQuoteRecordsForTier(items []*competitorquoterecorditem.CompetitorQuoteRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveDefaultCompetitorQuoteTiersFromRecord(items []*competitorquoterecorditem.CompetitorQuoteRecord) []*DefaultCompetitorQuoteTier {
	out := []*DefaultCompetitorQuoteTier{}
	for _, item := range items {
		derived := NewDefaultCompetitorQuoteTier(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeDefaultCompetitorQuoteTier(item *DefaultCompetitorQuoteTier) string {
	return competitorquoterecorditem.FallbackCompetitorQuoteThresholdBucket(item.EffectiveExposure())
}
