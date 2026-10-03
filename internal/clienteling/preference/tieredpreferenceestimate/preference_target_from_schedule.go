package tieredpreferenceestimate

import (
	wishlistschedule "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/schedule"
)

func SummarizeWishlistSchedulesForTarget(items []*wishlistschedule.WishlistSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DerivePreferenceTargetsFromSchedule(items []*wishlistschedule.WishlistSchedule) []*PreferenceTarget {
	out := []*PreferenceTarget{}
	for _, item := range items {
		derived := NewPreferenceTarget(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimatePreferenceTarget(item *PreferenceTarget) string {
	return wishlistschedule.ClassifyWeightedWishlistTier(item.EffectiveVolume())
}
