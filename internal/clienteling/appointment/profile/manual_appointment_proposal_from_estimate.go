package profile

import (
	preferencepreferenceestimate "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/preferenceestimate"
)

func SummarizeRollingPreferenceEstimatesForProposal(items []*preferencepreferenceestimate.RollingPreferenceEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveManualAppointmentProposalsFromEstimate(items []*preferencepreferenceestimate.RollingPreferenceEstimate) []*ManualAppointmentProposal {
	out := []*ManualAppointmentProposal{}
	for _, item := range items {
		derived := NewManualAppointmentProposal(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreManualAppointmentProposal(item *ManualAppointmentProposal) string {
	return preferencepreferenceestimate.RollingPreferenceEstimateBucket(item.WeightedValue())
}
