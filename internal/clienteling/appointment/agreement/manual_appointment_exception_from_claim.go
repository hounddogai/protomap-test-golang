package agreement

import (
	stylistexception "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/exception"
)

func SummarizeStylistClaimsForException(items []*stylistexception.StylistClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveManualAppointmentExceptionsFromClaim(items []*stylistexception.StylistClaim) []*ManualAppointmentException {
	out := []*ManualAppointmentException{}
	for _, item := range items {
		derived := NewManualAppointmentException(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateManualAppointmentException(item *ManualAppointmentException) string {
	return stylistexception.StylistClaimBucket(item.EffectiveVolume())
}
