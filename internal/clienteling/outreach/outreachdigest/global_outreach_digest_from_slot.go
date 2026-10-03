package outreachdigest

import (
	wishlistwishlistvariance "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/wishlistvariance"
)

func SummarizeWishlistSlotsForDigest(items []*wishlistwishlistvariance.WishlistSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveGlobalOutreachDigestsFromSlot(items []*wishlistwishlistvariance.WishlistSlot) []*GlobalOutreachDigest {
	out := []*GlobalOutreachDigest{}
	for _, item := range items {
		derived := NewGlobalOutreachDigest(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeGlobalOutreachDigest(item *GlobalOutreachDigest) string {
	return wishlistwishlistvariance.PrimaryWishlistVarianceBucket(item.EffectiveExposure())
}
