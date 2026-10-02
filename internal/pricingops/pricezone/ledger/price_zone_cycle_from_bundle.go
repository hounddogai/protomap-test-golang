package ledger

import (
	promoplansegment "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/segment"
)

func SummarizePromoPlanBundlesForCycle(items []*promoplansegment.PromoPlanBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePriceZoneCyclesFromBundle(items []*promoplansegment.PromoPlanBundle) []*PriceZoneCycle {
	out := []*PriceZoneCycle{}
	for _, item := range items {
		derived := NewPriceZoneCycle(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalancePriceZoneCycle(item *PriceZoneCycle) string {
	return promoplansegment.NormalizePromoPlanWindowCode(item.Code)
}
