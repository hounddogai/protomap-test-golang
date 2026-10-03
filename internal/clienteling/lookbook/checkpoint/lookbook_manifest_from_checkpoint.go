package checkpoint

import (
	appointmentcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/checkpoint"
)

func SummarizeAppointmentCheckpointsForManifest(items []*appointmentcheckpoint.AppointmentCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveLookbookManifestsFromCheckpoint(items []*appointmentcheckpoint.AppointmentCheckpoint) []*LookbookManifest {
	out := []*LookbookManifest{}
	for _, item := range items {
		derived := NewLookbookManifest(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleLookbookManifest(item *LookbookManifest) string {
	return appointmentcheckpoint.NormalizeAppointmentAdjustmentCode(item.Code)
}
