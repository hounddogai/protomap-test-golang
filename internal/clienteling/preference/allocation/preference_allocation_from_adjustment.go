package allocation

import (
	appointmentcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/checkpoint"
)

func SummarizePrimaryAppointmentAdjustmentsForAllocation(items []*appointmentcheckpoint.PrimaryAppointmentAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DerivePreferenceAllocationsFromAdjustment(items []*appointmentcheckpoint.PrimaryAppointmentAdjustment) []*PreferenceAllocation {
	out := []*PreferenceAllocation{}
	for _, item := range items {
		derived := NewPreferenceAllocation(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyPreferenceAllocation(item *PreferenceAllocation) string {
	return appointmentcheckpoint.ClassifyAppointmentException(item.NetVolume())
}
