package claim

import (
	competitorquoteestimate "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/estimate"
)

func SummarizeCompetitorQuoteProposalsForNotice(items []*competitorquoteestimate.CompetitorQuoteProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DerivePriceZoneNoticesFromProposal(items []*competitorquoteestimate.CompetitorQuoteProposal) []*PriceZoneNotice {
	out := []*PriceZoneNotice{}
	for _, item := range items {
		derived := NewPriceZoneNotice(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanPriceZoneNotice(item *PriceZoneNotice) string {
	return competitorquoteestimate.NormalizeCompetitorQuoteAuditCode(item.Code)
}
