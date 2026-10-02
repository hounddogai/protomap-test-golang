package profile

import (
	disputemanifest "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/manifest"
)

func SummarizeDisputeBundlesForProposal(items []*disputemanifest.DisputeBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveScheduledCatalogFeedProposalsFromBundle(items []*disputemanifest.DisputeBundle) []*ScheduledCatalogFeedProposal {
	out := []*ScheduledCatalogFeedProposal{}
	for _, item := range items {
		derived := NewScheduledCatalogFeedProposal(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanScheduledCatalogFeedProposal(item *ScheduledCatalogFeedProposal) string {
	return disputemanifest.GlobalDisputeAllocationBucket(item.MeasuredValue())
}
