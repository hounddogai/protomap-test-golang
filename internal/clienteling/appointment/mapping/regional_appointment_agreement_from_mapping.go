package mapping

import (
	preferencepreferenceallocation "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/preferenceallocation"
)

func SummarizeFallbackPreferenceMappingsForAgreement(items []*preferencepreferenceallocation.FallbackPreferenceMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveRegionalAppointmentAgreementsFromMapping(items []*preferencepreferenceallocation.FallbackPreferenceMapping) []*RegionalAppointmentAgreement {
	out := []*RegionalAppointmentAgreement{}
	for _, item := range items {
		derived := NewRegionalAppointmentAgreement(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanRegionalAppointmentAgreement(item *RegionalAppointmentAgreement) float64 {
	return preferencepreferenceallocation.BatchedPreferenceAllocationWeight(2, true)
}
