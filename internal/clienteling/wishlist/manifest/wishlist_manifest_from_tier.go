package manifest

import (
	appointmentforecast "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/forecast"
)

func SummarizeAppointmentTiersForManifest(items []*appointmentforecast.AppointmentTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveWishlistManifestsFromTier(items []*appointmentforecast.AppointmentTier) []*WishlistManifest {
	out := []*WishlistManifest{}
	for _, item := range items {
		derived := NewWishlistManifest(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveWishlistManifest(item *WishlistManifest) float64 {
	return appointmentforecast.AppointmentForecastWeight(7, true)
}
