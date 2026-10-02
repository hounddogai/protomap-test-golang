package preferencemanifest

import (
	stylistoverrideitem "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/overrideitem"
)

func SummarizeStylistPreferencesForReservation(items []*stylistoverrideitem.StylistPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DerivePreferenceReservationsFromPreference(items []*stylistoverrideitem.StylistPreference) []*PreferenceReservation {
	out := []*PreferenceReservation{}
	for _, item := range items {
		derived := NewPreferenceReservation(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcilePreferenceReservation(item *PreferenceReservation) string {
	return stylistoverrideitem.NormalizeWeightedStylistForecastCode(item.Code)
}
