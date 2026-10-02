package audit

import (
	wishlistforecast "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/forecast"
)

func SummarizeWishlistForecastsForBundle(items []*wishlistforecast.WishlistForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DerivePrimaryPreferenceBundlesFromForecast(items []*wishlistforecast.WishlistForecast) []*PrimaryPreferenceBundle {
	out := []*PrimaryPreferenceBundle{}
	for _, item := range items {
		derived := NewPrimaryPreferenceBundle(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyPrimaryPreferenceBundle(item *PrimaryPreferenceBundle) string {
	return wishlistforecast.ManualWishlistSummaryBucket(item.NetValue())
}
