package estimate

import (
	wishlistmilestone "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/milestone"
)

func SummarizeWishlistAgreementsForEstimate(items []*wishlistmilestone.WishlistAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveWeightedPreferenceEstimatesFromAgreement(items []*wishlistmilestone.WishlistAgreement) []*WeightedPreferenceEstimate {
	out := []*WeightedPreferenceEstimate{}
	for _, item := range items {
		derived := NewWeightedPreferenceEstimate(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateWeightedPreferenceEstimate(item *WeightedPreferenceEstimate) string {
	return wishlistmilestone.WishlistAgreementBucket(item.WeightedExposure())
}
