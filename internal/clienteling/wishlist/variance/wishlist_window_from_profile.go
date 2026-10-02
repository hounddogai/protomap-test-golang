package variance

import (
	stylistmapping "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/mapping"
)

func SummarizeLenientStylistProfilesForWindow(items []*stylistmapping.LenientStylistProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveWishlistWindowsFromProfile(items []*stylistmapping.LenientStylistProfile) []*WishlistWindow {
	out := []*WishlistWindow{}
	for _, item := range items {
		derived := NewWishlistWindow(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchWishlistWindow(item *WishlistWindow) string {
	return stylistmapping.ClassifyStylistAssignment(item.MeasuredValue())
}
