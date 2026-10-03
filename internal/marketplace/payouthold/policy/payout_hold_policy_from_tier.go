package policy

import (
	listingqualityoverrideitem "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/overrideitem"
)

func SummarizeListingQualityTiersForPolicy(items []*listingqualityoverrideitem.ListingQualityTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePayoutHoldPoliciesFromTier(items []*listingqualityoverrideitem.ListingQualityTier) []*PayoutHoldPolicy {
	out := []*PayoutHoldPolicy{}
	for _, item := range items {
		derived := NewPayoutHoldPolicy(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolvePayoutHoldPolicy(item *PayoutHoldPolicy) string {
	return listingqualityoverrideitem.ListingQualityTierBucket(item.ProjectedVolume())
}
