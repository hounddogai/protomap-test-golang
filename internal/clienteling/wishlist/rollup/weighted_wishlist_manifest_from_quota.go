package rollup

import (
	appointmenttier "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/tier"
)

func SummarizeAppointmentQuotasForManifest(items []*appointmenttier.AppointmentQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveWeightedWishlistManifestsFromQuota(items []*appointmenttier.AppointmentQuota) []*WeightedWishlistManifest {
	out := []*WeightedWishlistManifest{}
	for _, item := range items {
		derived := NewWeightedWishlistManifest(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignWeightedWishlistManifest(item *WeightedWishlistManifest) string {
	return appointmenttier.NormalizeAppointmentQuotaCode(item.Code)
}
