package mapping

import (
	wishlisttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/tier"
)

func SummarizeWishlistCyclesForRollup(items []*wishlisttier.WishlistCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveOutreachRollupsFromCycle(items []*wishlisttier.WishlistCycle) []*OutreachRollup {
	out := []*OutreachRollup{}
	for _, item := range items {
		derived := NewOutreachRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitOutreachRollup(item *OutreachRollup) string {
	return wishlisttier.WishlistPreferenceBucket(item.AdjustedValue())
}
