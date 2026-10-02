package schedule

import (
	priceladderledger "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/ledger"
)

func SummarizePriceLadderProposalsForSegment(items []*priceladderledger.PriceLadderProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveCompetitorQuoteSegmentsFromProposal(items []*priceladderledger.PriceLadderProposal) []*CompetitorQuoteSegment {
	out := []*CompetitorQuoteSegment{}
	for _, item := range items {
		derived := NewCompetitorQuoteSegment(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeCompetitorQuoteSegment(item *CompetitorQuoteSegment) string {
	return priceladderledger.NormalizePriceLadderLedgerCode(item.Code)
}
