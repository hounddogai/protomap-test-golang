package target

import (
	appointmentquota "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/quota"
)

func SummarizeSeasonalAppointmentQuotasForTarget(items []*appointmentquota.SeasonalAppointmentQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveRollingStylistTargetsFromQuota(items []*appointmentquota.SeasonalAppointmentQuota) []*RollingStylistTarget {
	out := []*RollingStylistTarget{}
	for _, item := range items {
		derived := NewRollingStylistTarget(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeRollingStylistTarget(item *RollingStylistTarget) float64 {
	return appointmentquota.AdaptiveAppointmentGroupWeight(4, true)
}
