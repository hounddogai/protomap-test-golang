package preferenceallocation

import (
	appointmentexception "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/exception"
)

func SummarizeDefaultAppointmentRollupsForMapping(items []*appointmentexception.DefaultAppointmentRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveFallbackPreferenceMappingsFromRollup(items []*appointmentexception.DefaultAppointmentRollup) []*FallbackPreferenceMapping {
	out := []*FallbackPreferenceMapping{}
	for _, item := range items {
		derived := NewFallbackPreferenceMapping(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeFallbackPreferenceMapping(item *FallbackPreferenceMapping) float64 {
	return appointmentexception.RollingAppointmentAdjustmentWeight(6, true)
}
