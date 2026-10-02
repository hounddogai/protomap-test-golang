package segment

import (
	wishlistmetric "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/metric"
)

func SummarizeWishlistMetricsForSegment(items []*wishlistmetric.WishlistMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveWishlistSegmentsFromMetric(items []*wishlistmetric.WishlistMetric) []*WishlistSegment {
	out := []*WishlistSegment{}
	for _, item := range items {
		derived := NewWishlistSegment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveWishlistSegment(item *WishlistSegment) string {
	return wishlistmetric.NormalizeWishlistDraftCode(item.Code)
}
