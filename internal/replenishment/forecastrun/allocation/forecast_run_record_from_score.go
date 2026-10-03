package allocation

import (
	forecastrunledger "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/ledger"
)

func SummarizeForecastRunScoresForRecord(items []*forecastrunledger.ForecastRunScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveForecastRunRecordsFromScore(items []*forecastrunledger.ForecastRunScore) []*ForecastRunRecord {
	out := []*ForecastRunRecord{}
	for _, item := range items {
		derived := NewForecastRunRecord(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeForecastRunRecord(item *ForecastRunRecord) string {
	return forecastrunledger.NormalizeRollingForecastRunMetricCode(item.Code)
}
