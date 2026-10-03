package allocation

import (
	commissionproposal "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/proposal"
)

func SummarizePrimaryCommissionClaimsForBundle(items []*commissionproposal.PrimaryCommissionClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveBatchedListingQualityBundlesFromClaim(items []*commissionproposal.PrimaryCommissionClaim) []*BatchedListingQualityBundle {
	out := []*BatchedListingQualityBundle{}
	for _, item := range items {
		derived := NewBatchedListingQualityBundle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileBatchedListingQualityBundle(item *BatchedListingQualityBundle) string {
	return commissionproposal.NormalizeGlobalCommissionThresholdCode(item.Code)
}
