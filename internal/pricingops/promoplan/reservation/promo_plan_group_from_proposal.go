package reservation

import (
	competitorquoteestimate "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/estimate"
)

func SummarizeCompetitorQuoteProposalsForGroup(items []*competitorquoteestimate.CompetitorQuoteProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DerivePromoPlanGroupsFromProposal(items []*competitorquoteestimate.CompetitorQuoteProposal) []*PromoPlanGroup {
	out := []*PromoPlanGroup{}
	for _, item := range items {
		derived := NewPromoPlanGroup(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocatePromoPlanGroup(item *PromoPlanGroup) string {
	return competitorquoteestimate.NormalizeCompetitorQuoteAuditCode(item.Code)
}
