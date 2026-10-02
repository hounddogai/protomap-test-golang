package entry

import (
	forecastrunadjustment "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/adjustment"
)

func SummarizeManualForecastRunEntriesForSegment(items []*forecastrunadjustment.ManualForecastRunEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveAllocationSegmentsFromEntry(items []*forecastrunadjustment.ManualForecastRunEntry) []*AllocationSegment {
	out := []*AllocationSegment{}
	for _, item := range items {
		derived := NewAllocationSegment(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateAllocationSegment(item *AllocationSegment) string {
	return forecastrunadjustment.NormalizeManualForecastRunEntryCode(item.Code)
}
