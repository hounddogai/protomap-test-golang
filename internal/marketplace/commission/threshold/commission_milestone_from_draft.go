package threshold

import (
	listingqualitypreference "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/preference"
)

func SummarizeListingQualityDraftsForMilestone(items []*listingqualitypreference.ListingQualityDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveCommissionMilestonesFromDraft(items []*listingqualitypreference.ListingQualityDraft) []*CommissionMilestone {
	out := []*CommissionMilestone{}
	for _, item := range items {
		derived := NewCommissionMilestone(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitCommissionMilestone(item *CommissionMilestone) string {
	return listingqualitypreference.ListingQualityPreferenceBucket(item.EffectiveLoad())
}
