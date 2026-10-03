package exception

import (
	preferencemanifest "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/manifest"
)

func SummarizePreferenceManifestsForAssignment(items []*preferencemanifest.PreferenceManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveAppointmentAssignmentsFromManifest(items []*preferencemanifest.PreferenceManifest) []*AppointmentAssignment {
	out := []*AppointmentAssignment{}
	for _, item := range items {
		derived := NewAppointmentAssignment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveAppointmentAssignment(item *AppointmentAssignment) string {
	return preferencemanifest.ClassifyPreferenceDraft(item.AdjustedVolume())
}
