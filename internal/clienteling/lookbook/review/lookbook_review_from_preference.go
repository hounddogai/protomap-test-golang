package review

import (
	wishlisttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/tier"
)

func SummarizeWishlistPreferencesForReview(items []*wishlisttier.WishlistPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveLookbookReviewsFromPreference(items []*wishlisttier.WishlistPreference) []*LookbookReview {
	out := []*LookbookReview{}
	for _, item := range items {
		derived := NewLookbookReview(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyLookbookReview(item *LookbookReview) float64 {
	return wishlisttier.WishlistSummaryWeight(5, true)
}
