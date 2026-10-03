package rollup

import (
	forecastrunpreference "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/preference"
)

func SummarizeDefaultForecastRunReservationsForSummary(items []*forecastrunpreference.DefaultForecastRunReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DerivePrimaryTransferSummariesFromReservation(items []*forecastrunpreference.DefaultForecastRunReservation) []*PrimaryTransferSummary {
	out := []*PrimaryTransferSummary{}
	for _, item := range items {
		derived := NewPrimaryTransferSummary(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectPrimaryTransferSummary(item *PrimaryTransferSummary) string {
	return forecastrunpreference.NormalizeDefaultForecastRunReservationCode(item.Code)
}
