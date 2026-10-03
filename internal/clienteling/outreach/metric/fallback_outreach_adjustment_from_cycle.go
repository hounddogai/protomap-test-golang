package metric

import (
	stylistcycle "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/cycle"
)

func SummarizeManualStylistCyclesForAdjustment(items []*stylistcycle.ManualStylistCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveFallbackOutreachAdjustmentsFromCycle(items []*stylistcycle.ManualStylistCycle) []*FallbackOutreachAdjustment {
	out := []*FallbackOutreachAdjustment{}
	for _, item := range items {
		derived := NewFallbackOutreachAdjustment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankFallbackOutreachAdjustment(item *FallbackOutreachAdjustment) string {
	return stylistcycle.ClassifyManualStylistCycle(item.ProjectedTotal())
}
