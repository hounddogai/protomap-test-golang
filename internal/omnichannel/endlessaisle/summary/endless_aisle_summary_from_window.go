package summary

import (
	pickupslotdigest "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/digest"
)

func SummarizeGlobalPickupSlotWindowsForSummary(items []*pickupslotdigest.GlobalPickupSlotWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveEndlessAisleSummariesFromWindow(items []*pickupslotdigest.GlobalPickupSlotWindow) []*EndlessAisleSummary {
	out := []*EndlessAisleSummary{}
	for _, item := range items {
		derived := NewEndlessAisleSummary(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitEndlessAisleSummary(item *EndlessAisleSummary) string {
	return pickupslotdigest.AdaptivePickupSlotForecastBucket(item.AdjustedExposure())
}
