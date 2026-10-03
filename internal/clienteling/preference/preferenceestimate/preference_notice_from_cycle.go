package preferenceestimate

import (
	wishlisttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/tier"
)

func SummarizeWishlistCyclesForNotice(items []*wishlisttier.WishlistCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DerivePreferenceNoticesFromCycle(items []*wishlisttier.WishlistCycle) []*PreferenceNotice {
	out := []*PreferenceNotice{}
	for _, item := range items {
		derived := NewPreferenceNotice(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyPreferenceNotice(item *PreferenceNotice) string {
	return wishlisttier.NormalizeWishlistCycleCode(item.Code)
}
