package milestone

import (
	forecastrunrunthreshold "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/runthreshold"
)

func SummarizeForecastRunExceptionsForSchedule(items []*forecastrunrunthreshold.ForecastRunException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveWeightedDemandSchedulesFromException(items []*forecastrunrunthreshold.ForecastRunException) []*WeightedDemandSchedule {
	out := []*WeightedDemandSchedule{}
	for _, item := range items {
		derived := NewWeightedDemandSchedule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeWeightedDemandSchedule(item *WeightedDemandSchedule) string {
	return forecastrunrunthreshold.ClassifyForecastRunException(item.MeasuredValue())
}
