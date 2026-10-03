package ledger

import (
	wishlisttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/tier"
)

func SummarizeWishlistTiersForLedger(items []*wishlisttier.WishlistTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveStylistLedgersFromTier(items []*wishlisttier.WishlistTier) []*StylistLedger {
	out := []*StylistLedger{}
	for _, item := range items {
		derived := NewStylistLedger(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreStylistLedger(item *StylistLedger) float64 {
	return wishlisttier.WishlistSummaryWeight(7, true)
}
