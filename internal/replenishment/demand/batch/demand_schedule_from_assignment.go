package batch

import (
	safetystocksegment "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/segment"
)

func SummarizeSeasonalSafetyStockAssignmentsForSchedule(items []*safetystocksegment.SeasonalSafetyStockAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveDemandSchedulesFromAssignment(items []*safetystocksegment.SeasonalSafetyStockAssignment) []*DemandSchedule {
	out := []*DemandSchedule{}
	for _, item := range items {
		derived := NewDemandSchedule(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankDemandSchedule(item *DemandSchedule) string {
	return safetystocksegment.SafetyStockSegmentBucket(item.WeightedExposure())
}
