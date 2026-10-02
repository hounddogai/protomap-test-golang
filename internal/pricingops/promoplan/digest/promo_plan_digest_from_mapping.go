package digest

import (
	competitorquoteagreement "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/agreement"
)

func SummarizeGlobalCompetitorQuoteMappingsForDigest(items []*competitorquoteagreement.GlobalCompetitorQuoteMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DerivePromoPlanDigestsFromMapping(items []*competitorquoteagreement.GlobalCompetitorQuoteMapping) []*PromoPlanDigest {
	out := []*PromoPlanDigest{}
	for _, item := range items {
		derived := NewPromoPlanDigest(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimatePromoPlanDigest(item *PromoPlanDigest) string {
	return competitorquoteagreement.CompetitorQuoteMappingBucket(item.AdjustedVolume())
}
