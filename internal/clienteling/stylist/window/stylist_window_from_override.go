package window

import (
	wishlistmilestone "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/milestone"
)

func SummarizeWishlistOverridesForWindow(items []*wishlistmilestone.WishlistOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveStylistWindowsFromOverride(items []*wishlistmilestone.WishlistOverride) []*StylistWindow {
	out := []*StylistWindow{}
	for _, item := range items {
		derived := NewStylistWindow(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreStylistWindow(item *StylistWindow) string {
	return wishlistmilestone.WishlistOverrideBucket(item.WeightedTotal())
}
