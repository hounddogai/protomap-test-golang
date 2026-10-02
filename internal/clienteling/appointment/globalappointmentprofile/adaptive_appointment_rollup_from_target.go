package globalappointmentprofile

import (
	stylisttarget "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/target"
)

func SummarizeRollingStylistTargetsForRollup(items []*stylisttarget.RollingStylistTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveAdaptiveAppointmentRollupsFromTarget(items []*stylisttarget.RollingStylistTarget) []*AdaptiveAppointmentRollup {
	out := []*AdaptiveAppointmentRollup{}
	for _, item := range items {
		derived := NewAdaptiveAppointmentRollup(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreAdaptiveAppointmentRollup(item *AdaptiveAppointmentRollup) float64 {
	return stylisttarget.StylistQuotaWeight(2, true)
}
