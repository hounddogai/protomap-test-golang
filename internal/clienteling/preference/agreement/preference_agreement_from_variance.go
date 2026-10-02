package agreement

import (
	appointmentvariance "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/variance"
)

func SummarizeAppointmentVariancesForAgreement(items []*appointmentvariance.AppointmentVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DerivePreferenceAgreementsFromVariance(items []*appointmentvariance.AppointmentVariance) []*PreferenceAgreement {
	out := []*PreferenceAgreement{}
	for _, item := range items {
		derived := NewPreferenceAgreement(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyPreferenceAgreement(item *PreferenceAgreement) float64 {
	return appointmentvariance.AppointmentVarianceWeight(5, true)
}
