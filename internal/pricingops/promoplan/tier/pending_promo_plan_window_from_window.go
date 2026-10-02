package tier

import (
	promoplansegment "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/segment"
)

func SummarizePromoPlanWindowsForWindow(items []*promoplansegment.PromoPlanWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePendingPromoPlanWindowsFromWindow(items []*promoplansegment.PromoPlanWindow) []*PendingPromoPlanWindow {
	out := []*PendingPromoPlanWindow{}
	for _, item := range items {
		derived := NewPendingPromoPlanWindow(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DerivePendingPromoPlanWindow(item *PendingPromoPlanWindow) string {
	return promoplansegment.ClassifyPromoPlanWindow(item.AdjustedLoad())
}
