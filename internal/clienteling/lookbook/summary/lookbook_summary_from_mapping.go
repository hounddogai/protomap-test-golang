package summary

import (
	appointmentmapping "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/mapping"
)

func SummarizeAppointmentMappingsForSummary(items []*appointmentmapping.AppointmentMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveLookbookSummariesFromMapping(items []*appointmentmapping.AppointmentMapping) []*LookbookSummary {
	out := []*LookbookSummary{}
	for _, item := range items {
		derived := NewLookbookSummary(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileLookbookSummary(item *LookbookSummary) string {
	return appointmentmapping.ClassifyAppointmentRule(item.ProjectedTotal())
}
