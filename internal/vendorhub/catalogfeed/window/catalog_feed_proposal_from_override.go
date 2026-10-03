package window

import (
	disputeoverrideitem "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/overrideitem"
)

func SummarizeDisputeOverridesForProposal(items []*disputeoverrideitem.DisputeOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveCatalogFeedProposalsFromOverride(items []*disputeoverrideitem.DisputeOverride) []*CatalogFeedProposal {
	out := []*CatalogFeedProposal{}
	for _, item := range items {
		derived := NewCatalogFeedProposal(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleCatalogFeedProposal(item *CatalogFeedProposal) string {
	return disputeoverrideitem.DisputeManifestBucket(item.AdjustedExposure())
}
