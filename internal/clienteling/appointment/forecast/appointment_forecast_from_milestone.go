package forecast

import (
	wishlistmilestone "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/milestone"
)

func SummarizeWishlistMilestonesForForecast(items []*wishlistmilestone.WishlistMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveAppointmentForecastsFromMilestone(items []*wishlistmilestone.WishlistMilestone) []*AppointmentForecast {
	out := []*AppointmentForecast{}
	for _, item := range items {
		derived := NewAppointmentForecast(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeAppointmentForecast(item *AppointmentForecast) string {
	return wishlistmilestone.WishlistAgreementBucket(item.EffectiveExposure())
}
