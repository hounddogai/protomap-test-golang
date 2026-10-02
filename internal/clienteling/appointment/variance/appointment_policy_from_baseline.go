package variance

import (
	wishlistexception "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/exception"
)

func SummarizeWishlistBaselinesForPolicy(items []*wishlistexception.WishlistBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveAppointmentPoliciesFromBaseline(items []*wishlistexception.WishlistBaseline) []*AppointmentPolicy {
	out := []*AppointmentPolicy{}
	for _, item := range items {
		derived := NewAppointmentPolicy(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeAppointmentPolicy(item *AppointmentPolicy) float64 {
	return wishlistexception.WeightedWishlistExceptionWeight(4, true)
}
