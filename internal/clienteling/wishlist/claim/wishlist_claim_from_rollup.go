package claim

import (
	stylistrollup "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/rollup"
)

func SummarizeLenientStylistRollupsForClaim(items []*stylistrollup.LenientStylistRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveWishlistClaimsFromRollup(items []*stylistrollup.LenientStylistRollup) []*WishlistClaim {
	out := []*WishlistClaim{}
	for _, item := range items {
		derived := NewWishlistClaim(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeWishlistClaim(item *WishlistClaim) float64 {
	return stylistrollup.LenientStylistRollupWeight(6, true)
}
