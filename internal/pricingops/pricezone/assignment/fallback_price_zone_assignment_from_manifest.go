package assignment

import (
	competitorquotemanifest "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/manifest"
)

func SummarizeCompetitorQuoteManifestsForAssignment(items []*competitorquotemanifest.CompetitorQuoteManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveFallbackPriceZoneAssignmentsFromManifest(items []*competitorquotemanifest.CompetitorQuoteManifest) []*FallbackPriceZoneAssignment {
	out := []*FallbackPriceZoneAssignment{}
	for _, item := range items {
		derived := NewFallbackPriceZoneAssignment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyFallbackPriceZoneAssignment(item *FallbackPriceZoneAssignment) string {
	return competitorquotemanifest.NormalizeCompetitorQuoteAdjustmentCode(item.Code)
}
