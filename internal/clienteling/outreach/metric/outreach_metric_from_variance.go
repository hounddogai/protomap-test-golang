package metric

import (
	appointmentvariance "github.com/hounddogai/protomap-test-golang/internal/clienteling/appointment/variance"
)

func SummarizeAppointmentVariancesForMetric(items []*appointmentvariance.AppointmentVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveOutreachMetricsFromVariance(items []*appointmentvariance.AppointmentVariance) []*OutreachMetric {
	out := []*OutreachMetric{}
	for _, item := range items {
		derived := NewOutreachMetric(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreOutreachMetric(item *OutreachMetric) float64 {
	return appointmentvariance.AppointmentVarianceWeight(4, true)
}
