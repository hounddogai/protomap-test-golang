package preferencemanifest

import (
	appointmentmapping "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/mapping"
)

func SummarizeAppointmentRulesForManifest(items []*appointmentmapping.AppointmentRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveDefaultPreferenceManifestsFromRule(items []*appointmentmapping.AppointmentRule) []*DefaultPreferenceManifest {
	out := []*DefaultPreferenceManifest{}
	for _, item := range items {
		derived := NewDefaultPreferenceManifest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateDefaultPreferenceManifest(item *DefaultPreferenceManifest) string {
	return appointmentmapping.RegionalAppointmentAgreementBucket(item.AdjustedValue())
}
