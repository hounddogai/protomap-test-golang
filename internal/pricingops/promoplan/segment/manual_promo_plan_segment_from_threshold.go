package segment

import (
	pricezonebatch "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/batch"
)

func SummarizeRollingPriceZoneThresholdsForSegment(items []*pricezonebatch.RollingPriceZoneThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveManualPromoPlanSegmentsFromThreshold(items []*pricezonebatch.RollingPriceZoneThreshold) []*ManualPromoPlanSegment {
	out := []*ManualPromoPlanSegment{}
	for _, item := range items {
		derived := NewManualPromoPlanSegment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectManualPromoPlanSegment(item *ManualPromoPlanSegment) string {
	return pricezonebatch.ClassifyRollingPriceZoneThreshold(item.MeasuredValue())
}
