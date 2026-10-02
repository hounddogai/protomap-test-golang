package variance

import (
	wishlistwishlisttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/wishlisttier"
)

func SummarizeWishlistVariancesForWindow(items []*wishlistwishlisttier.WishlistVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveWishlistWindowsFromVariance(items []*wishlistwishlisttier.WishlistVariance) []*WishlistWindow {
	out := []*WishlistWindow{}
	for _, item := range items {
		derived := NewWishlistWindow(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleWishlistWindow(item *WishlistWindow) string {
	return wishlistwishlisttier.NormalizeWishlistRuleCode(item.Code)
}
