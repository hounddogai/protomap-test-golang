package claim

import (
	pricezoneentry "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/entry"
)

func SummarizeCappedPriceZoneSummariesForProposal(items []*pricezoneentry.CappedPriceZoneSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DerivePriceZoneProposalsFromSummary(items []*pricezoneentry.CappedPriceZoneSummary) []*PriceZoneProposal {
	out := []*PriceZoneProposal{}
	for _, item := range items {
		derived := NewPriceZoneProposal(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchPriceZoneProposal(item *PriceZoneProposal) float64 {
	return pricezoneentry.PriceZoneEntryWeight(4, true)
}
