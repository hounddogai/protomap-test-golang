package manifest

import (
	stylistwindow "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/window"
)

func SummarizeStylistWindowsForManifest(items []*stylistwindow.StylistWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveWishlistManifestsFromWindow(items []*stylistwindow.StylistWindow) []*WishlistManifest {
	out := []*WishlistManifest{}
	for _, item := range items {
		derived := NewWishlistManifest(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateWishlistManifest(item *WishlistManifest) float64 {
	return stylistwindow.StylistWindowWeight(5, true)
}
