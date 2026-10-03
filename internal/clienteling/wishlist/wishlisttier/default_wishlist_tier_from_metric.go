package wishlisttier

import (
	appointmentagreement "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/agreement"
)

func SummarizeAppointmentMetricsForTier(items []*appointmentagreement.AppointmentMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveDefaultWishlistTiersFromMetric(items []*appointmentagreement.AppointmentMetric) []*DefaultWishlistTier {
	out := []*DefaultWishlistTier{}
	for _, item := range items {
		derived := NewDefaultWishlistTier(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateDefaultWishlistTier(item *DefaultWishlistTier) string {
	return appointmentagreement.NormalizeManualAppointmentExceptionCode(item.Code)
}
