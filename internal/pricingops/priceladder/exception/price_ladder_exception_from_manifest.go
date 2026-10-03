package exception

import (
	competitorquotemanifest "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/manifest"
)

func SummarizeCompetitorQuoteManifestsForException(items []*competitorquotemanifest.CompetitorQuoteManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DerivePriceLadderExceptionsFromManifest(items []*competitorquotemanifest.CompetitorQuoteManifest) []*PriceLadderException {
	out := []*PriceLadderException{}
	for _, item := range items {
		derived := NewPriceLadderException(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolvePriceLadderException(item *PriceLadderException) string {
	return competitorquotemanifest.NormalizeCompetitorQuoteManifestCode(item.Code)
}
