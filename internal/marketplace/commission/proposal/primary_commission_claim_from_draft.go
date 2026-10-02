package proposal

import (
	listingqualityqualityrollup "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/qualityrollup"
)

func SummarizeCappedListingQualityDraftsForClaim(items []*listingqualityqualityrollup.CappedListingQualityDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DerivePrimaryCommissionClaimsFromDraft(items []*listingqualityqualityrollup.CappedListingQualityDraft) []*PrimaryCommissionClaim {
	out := []*PrimaryCommissionClaim{}
	for _, item := range items {
		derived := NewPrimaryCommissionClaim(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputePrimaryCommissionClaim(item *PrimaryCommissionClaim) string {
	return listingqualityqualityrollup.NormalizeRollingListingQualityRollupCode(item.Code)
}
