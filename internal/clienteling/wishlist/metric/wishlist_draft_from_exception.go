package metric

import (
	wishlistbudget "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/budget"
)

func SummarizeWishlistExceptionsForDraft(items []*wishlistbudget.WishlistException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveWishlistDraftsFromException(items []*wishlistbudget.WishlistException) []*WishlistDraft {
	out := []*WishlistDraft{}
	for _, item := range items {
		derived := NewWishlistDraft(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitWishlistDraft(item *WishlistDraft) string {
	return wishlistbudget.NormalizeWishlistCheckpointCode(item.Code)
}
