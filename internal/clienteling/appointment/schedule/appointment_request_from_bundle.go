package schedule

import (
	wishlistbudget "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/budget"
)

func SummarizeWishlistBundlesForRequest(items []*wishlistbudget.WishlistBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveAppointmentRequestsFromBundle(items []*wishlistbudget.WishlistBundle) []*AppointmentRequest {
	out := []*AppointmentRequest{}
	for _, item := range items {
		derived := NewAppointmentRequest(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignAppointmentRequest(item *AppointmentRequest) float64 {
	return wishlistbudget.WishlistBudgetWeight(2, true)
}
