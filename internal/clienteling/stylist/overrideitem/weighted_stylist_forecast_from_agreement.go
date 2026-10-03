package overrideitem

import (
	appointmentmapping "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/mapping"
)

func SummarizeRegionalAppointmentAgreementsForForecast(items []*appointmentmapping.RegionalAppointmentAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveWeightedStylistForecastsFromAgreement(items []*appointmentmapping.RegionalAppointmentAgreement) []*WeightedStylistForecast {
	out := []*WeightedStylistForecast{}
	for _, item := range items {
		derived := NewWeightedStylistForecast(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateWeightedStylistForecast(item *WeightedStylistForecast) string {
	return appointmentmapping.ClassifyDefaultAppointmentBundle(item.MeasuredValue())
}
