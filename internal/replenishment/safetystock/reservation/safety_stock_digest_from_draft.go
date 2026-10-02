package reservation

import (
	forecastrunadjustment "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/adjustment"
)

func SummarizeForecastRunDraftsForDigest(items []*forecastrunadjustment.ForecastRunDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveSafetyStockDigestsFromDraft(items []*forecastrunadjustment.ForecastRunDraft) []*SafetyStockDigest {
	out := []*SafetyStockDigest{}
	for _, item := range items {
		derived := NewSafetyStockDigest(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitSafetyStockDigest(item *SafetyStockDigest) string {
	return forecastrunadjustment.NormalizeManualForecastRunEntryCode(item.Code)
}
