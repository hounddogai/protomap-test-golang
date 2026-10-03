package slot

import (
	appointmentquota "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/quota"
)

func SummarizeAppointmentMilestonesForCheckpoint(items []*appointmentquota.AppointmentMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveRegionalPreferenceCheckpointsFromMilestone(items []*appointmentquota.AppointmentMilestone) []*RegionalPreferenceCheckpoint {
	out := []*RegionalPreferenceCheckpoint{}
	for _, item := range items {
		derived := NewRegionalPreferenceCheckpoint(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleRegionalPreferenceCheckpoint(item *RegionalPreferenceCheckpoint) string {
	return appointmentquota.AppointmentMilestoneBucket(item.NetVolume())
}
