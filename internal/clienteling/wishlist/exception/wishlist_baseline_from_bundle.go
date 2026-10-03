package exception

import (
	appointmentdraft "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/draft"
)

func SummarizePrimaryAppointmentBundlesForBaseline(items []*appointmentdraft.PrimaryAppointmentBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveWishlistBaselinesFromBundle(items []*appointmentdraft.PrimaryAppointmentBundle) []*WishlistBaseline {
	out := []*WishlistBaseline{}
	for _, item := range items {
		derived := NewWishlistBaseline(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceWishlistBaseline(item *WishlistBaseline) float64 {
	return appointmentdraft.AppointmentDraftWeight(2, true)
}
