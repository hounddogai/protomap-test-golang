package window

import (
	basketbasketadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/basket/basketadjustment"
)

func SummarizeGlobalBasketRollupsForWindow(items []*basketbasketadjustment.GlobalBasketRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFunnelWindowsFromRollup(items []*basketbasketadjustment.GlobalBasketRollup) []*FunnelWindow {
	out := []*FunnelWindow{}
	for _, item := range items {
		derived := NewFunnelWindow(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeFunnelWindow(item *FunnelWindow) string {
	return basketbasketadjustment.ClassifyGlobalBasketRollup(item.NetVolume())
}
