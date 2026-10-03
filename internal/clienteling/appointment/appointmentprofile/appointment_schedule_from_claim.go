package appointmentprofile

import (
	lookbooklookbookcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/lookbookcheckpoint"
)

func SummarizeLookbookClaimsForSchedule(items []*lookbooklookbookcheckpoint.LookbookClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveAppointmentSchedulesFromClaim(items []*lookbooklookbookcheckpoint.LookbookClaim) []*AppointmentSchedule {
	out := []*AppointmentSchedule{}
	for _, item := range items {
		derived := NewAppointmentSchedule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanAppointmentSchedule(item *AppointmentSchedule) string {
	return lookbooklookbookcheckpoint.ClassifyLookbookProposal(item.AdjustedValue())
}
