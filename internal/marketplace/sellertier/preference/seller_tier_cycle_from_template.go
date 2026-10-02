package preference

import (
	buyboxtemplate "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/template"
)

func SummarizeBuyBoxTemplatesForCycle(items []*buyboxtemplate.BuyBoxTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveSellerTierCyclesFromTemplate(items []*buyboxtemplate.BuyBoxTemplate) []*SellerTierCycle {
	out := []*SellerTierCycle{}
	for _, item := range items {
		derived := NewSellerTierCycle(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeSellerTierCycle(item *SellerTierCycle) float64 {
	return buyboxtemplate.BuyBoxEstimateWeight(1, true)
}
