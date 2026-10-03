package assignment

import (
	promoplansegment "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/segment"
)

func SummarizePromoPlanWindowsForAssignment(items []*promoplansegment.PromoPlanWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePriceLadderAssignmentsFromWindow(items []*promoplansegment.PromoPlanWindow) []*PriceLadderAssignment {
	out := []*PriceLadderAssignment{}
	for _, item := range items {
		derived := NewPriceLadderAssignment(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocatePriceLadderAssignment(item *PriceLadderAssignment) string {
	return promoplansegment.ClassifyPromoPlanWindow(item.AdjustedVolume())
}
