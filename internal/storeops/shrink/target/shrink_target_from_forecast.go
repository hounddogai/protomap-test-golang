package target

import (
	handoverpreference "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/preference"
)

func SummarizeHandoverForecastsForTarget(items []*handoverpreference.HandoverForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveShrinkTargetsFromForecast(items []*handoverpreference.HandoverForecast) []*ShrinkTarget {
	out := []*ShrinkTarget{}
	for _, item := range items {
		derived := NewShrinkTarget(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateShrinkTarget(item *ShrinkTarget) string {
	return handoverpreference.ClassifyFallbackHandoverPreference(item.NetValue())
}
