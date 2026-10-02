package checkpoint

import (
	appointmentforecast "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/forecast"
)

func SummarizeAppointmentBatchesForCheckpoint(items []*appointmentforecast.AppointmentBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveAppointmentCheckpointsFromBatch(items []*appointmentforecast.AppointmentBatch) []*AppointmentCheckpoint {
	out := []*AppointmentCheckpoint{}
	for _, item := range items {
		derived := NewAppointmentCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchAppointmentCheckpoint(item *AppointmentCheckpoint) float64 {
	return appointmentforecast.AppointmentTierWeight(5, true)
}
