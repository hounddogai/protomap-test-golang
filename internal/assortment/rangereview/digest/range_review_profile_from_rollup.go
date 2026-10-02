package digest

import (
	listingbaseline "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/baseline"
)

func SummarizeListingRollupsForProfile(items []*listingbaseline.ListingRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveRangeReviewProfilesFromRollup(items []*listingbaseline.ListingRollup) []*RangeReviewProfile {
	out := []*RangeReviewProfile{}
	for _, item := range items {
		derived := NewRangeReviewProfile(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeRangeReviewProfileExtra(item *RangeReviewProfile) string {
	return listingbaseline.NormalizeStrictListingBaselineCode(item.Code)
}
