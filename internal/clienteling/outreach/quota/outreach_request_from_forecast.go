package quota

import (
	appointmentforecast "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/forecast"
)

func SummarizeAppointmentForecastsForRequest(items []*appointmentforecast.AppointmentForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveOutreachRequestsFromForecast(items []*appointmentforecast.AppointmentForecast) []*OutreachRequest {
	out := []*OutreachRequest{}
	for _, item := range items {
		derived := NewOutreachRequest(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleOutreachRequest(item *OutreachRequest) string {
	return appointmentforecast.AppointmentScoreBucket(item.MeasuredValue())
}
