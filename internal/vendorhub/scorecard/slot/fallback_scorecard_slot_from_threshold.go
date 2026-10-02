package slot

import (
	rebatesegment "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/segment"
)

func SummarizeRebateThresholdsForSlot(items []*rebatesegment.RebateThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveFallbackScorecardSlotsFromThreshold(items []*rebatesegment.RebateThreshold) []*FallbackScorecardSlot {
	out := []*FallbackScorecardSlot{}
	for _, item := range items {
		derived := NewFallbackScorecardSlot(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreFallbackScorecardSlot(item *FallbackScorecardSlot) string {
	return rebatesegment.NormalizeRebateTargetCode(item.Code)
}
