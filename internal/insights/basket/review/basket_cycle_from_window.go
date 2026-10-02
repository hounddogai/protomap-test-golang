package review

import (
	basketwindow "github.com/hounddogai/protomap-test-golang/internal/insights/basket/window"
)

func SummarizeBasketWindowsForCycle(items []*basketwindow.BasketWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveBasketCyclesFromWindow(items []*basketwindow.BasketWindow) []*BasketCycle {
	out := []*BasketCycle{}
	for _, item := range items {
		derived := NewBasketCycle(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateBasketCycle(item *BasketCycle) string {
	return basketwindow.ClassifyBasketWindow(item.AdjustedLoad())
}
