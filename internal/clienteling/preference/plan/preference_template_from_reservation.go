package plan

import (
	appointmentappointmentprofile "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/appointmentprofile"
)

func SummarizeAppointmentReservationsForTemplate(items []*appointmentappointmentprofile.AppointmentReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DerivePreferenceTemplatesFromReservation(items []*appointmentappointmentprofile.AppointmentReservation) []*PreferenceTemplate {
	out := []*PreferenceTemplate{}
	for _, item := range items {
		derived := NewPreferenceTemplate(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyPreferenceTemplate(item *PreferenceTemplate) string {
	return appointmentappointmentprofile.ClassifyAppointmentReservation(item.WeightedTotal())
}
