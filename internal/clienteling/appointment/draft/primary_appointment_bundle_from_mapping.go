package draft

import (
	appointmentmapping "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/mapping"
)

func SummarizeAppointmentMappingsForBundle(items []*appointmentmapping.AppointmentMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DerivePrimaryAppointmentBundlesFromMapping(items []*appointmentmapping.AppointmentMapping) []*PrimaryAppointmentBundle {
	out := []*PrimaryAppointmentBundle{}
	for _, item := range items {
		derived := NewPrimaryAppointmentBundle(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocatePrimaryAppointmentBundle(item *PrimaryAppointmentBundle) string {
	return appointmentmapping.AppointmentMappingBucket(item.MeasuredValue())
}
