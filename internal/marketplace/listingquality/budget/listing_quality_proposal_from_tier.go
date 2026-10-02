package budget

import (
	buyboxtier "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/tier"
)

func SummarizeBuyBoxTiersForProposal(items []*buyboxtier.BuyBoxTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveListingQualityProposalsFromTier(items []*buyboxtier.BuyBoxTier) []*ListingQualityProposal {
	out := []*ListingQualityProposal{}
	for _, item := range items {
		derived := NewListingQualityProposal(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveListingQualityProposal(item *ListingQualityProposal) float64 {
	return buyboxtier.BuyBoxAuditWeight(1, true)
}
