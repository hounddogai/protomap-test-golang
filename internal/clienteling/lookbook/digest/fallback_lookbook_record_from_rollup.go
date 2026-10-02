package digest

import (
	appointmentexception "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/exception"
)

func SummarizeDefaultAppointmentRollupsForRecord(items []*appointmentexception.DefaultAppointmentRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveFallbackLookbookRecordsFromRollup(items []*appointmentexception.DefaultAppointmentRollup) []*FallbackLookbookRecord {
	out := []*FallbackLookbookRecord{}
	for _, item := range items {
		derived := NewFallbackLookbookRecord(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchFallbackLookbookRecord(item *FallbackLookbookRecord) string {
	return appointmentexception.CappedAppointmentExceptionBucket(item.WeightedTotal())
}
