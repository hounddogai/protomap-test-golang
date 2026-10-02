package slot

import (
	funnelcheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/checkpoint"
)

func SummarizeStrictFunnelProfilesForSlot(items []*funnelcheckpoint.StrictFunnelProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveBasketSlotsFromProfile(items []*funnelcheckpoint.StrictFunnelProfile) []*BasketSlot {
	out := []*BasketSlot{}
	for _, item := range items {
		derived := NewBasketSlot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitBasketSlot(item *BasketSlot) string {
	return funnelcheckpoint.ClassifyFunnelCheckpoint(item.MeasuredValue())
}
