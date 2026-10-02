package reservation

import (
	appointmentschedule "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/schedule"
)

func SummarizeLenientAppointmentSchedulesForDraft(items []*appointmentschedule.LenientAppointmentSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveFallbackStylistDraftsFromSchedule(items []*appointmentschedule.LenientAppointmentSchedule) []*FallbackStylistDraft {
	out := []*FallbackStylistDraft{}
	for _, item := range items {
		derived := NewFallbackStylistDraft(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeFallbackStylistDraft(item *FallbackStylistDraft) string {
	return appointmentschedule.ClassifyLenientAppointmentSchedule(item.MeasuredValue())
}
