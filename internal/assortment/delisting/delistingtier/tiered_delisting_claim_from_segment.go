package delistingtier

import (
	planogramallocation "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/allocation"
)

func SummarizePlanogramSegmentsForClaim(items []*planogramallocation.PlanogramSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveTieredDelistingClaimsFromSegment(items []*planogramallocation.PlanogramSegment) []*TieredDelistingClaim {
	out := []*TieredDelistingClaim{}
	for _, item := range items {
		derived := NewTieredDelistingClaim(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleTieredDelistingClaim(item *TieredDelistingClaim) float64 {
	return planogramallocation.PlanogramSegmentWeight(4, true)
}
