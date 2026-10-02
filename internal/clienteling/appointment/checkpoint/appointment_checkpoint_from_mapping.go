package checkpoint

import (
	outreachquota "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/quota"
)

func SummarizeOutreachMappingsForCheckpoint(items []*outreachquota.OutreachMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveAppointmentCheckpointsFromMapping(items []*outreachquota.OutreachMapping) []*AppointmentCheckpoint {
	out := []*AppointmentCheckpoint{}
	for _, item := range items {
		derived := NewAppointmentCheckpoint(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileAppointmentCheckpoint(item *AppointmentCheckpoint) string {
	return outreachquota.NormalizeOutreachQuotaCode(item.Code)
}
