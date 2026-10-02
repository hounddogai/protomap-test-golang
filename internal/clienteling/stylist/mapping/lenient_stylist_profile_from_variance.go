package mapping

import (
	wishlistwishlisttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/wishlisttier"
)

func SummarizeWishlistVariancesForProfile(items []*wishlistwishlisttier.WishlistVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveLenientStylistProfilesFromVariance(items []*wishlistwishlisttier.WishlistVariance) []*LenientStylistProfile {
	out := []*LenientStylistProfile{}
	for _, item := range items {
		derived := NewLenientStylistProfile(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankLenientStylistProfile(item *LenientStylistProfile) string {
	return wishlistwishlisttier.ClassifyWishlistVariance(item.MeasuredValue())
}
