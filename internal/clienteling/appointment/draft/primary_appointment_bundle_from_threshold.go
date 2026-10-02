package draft

import (
	preferencepreferencemanifest "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/preferencemanifest"
)

func SummarizePreferenceThresholdsForBundle(items []*preferencepreferencemanifest.PreferenceThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DerivePrimaryAppointmentBundlesFromThreshold(items []*preferencepreferencemanifest.PreferenceThreshold) []*PrimaryAppointmentBundle {
	out := []*PrimaryAppointmentBundle{}
	for _, item := range items {
		derived := NewPrimaryAppointmentBundle(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizePrimaryAppointmentBundle(item *PrimaryAppointmentBundle) string {
	return preferencepreferencemanifest.PreferenceReservationBucket(item.MeasuredValue())
}
