package mapping

import (
	stylistentry "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/entry"
)

func SummarizeStylistCyclesForBundle(items []*stylistentry.StylistCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveDefaultAppointmentBundlesFromCycle(items []*stylistentry.StylistCycle) []*DefaultAppointmentBundle {
	out := []*DefaultAppointmentBundle{}
	for _, item := range items {
		derived := NewDefaultAppointmentBundle(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeDefaultAppointmentBundle(item *DefaultAppointmentBundle) float64 {
	return stylistentry.TieredStylistEntryWeight(8, true)
}
