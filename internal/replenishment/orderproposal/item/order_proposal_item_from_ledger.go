package item

import (
	safetystockforecast "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/forecast"
)

func SummarizeCappedSafetyStockLedgersForItem(items []*safetystockforecast.CappedSafetyStockLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, itemValue := range items {
		if itemValue.IsTerminal() {
			continue
		}
		totals[itemValue.GroupKey()] += itemValue.EffectiveTotal()
	}
	return totals
}

func DeriveOrderProposalItemsFromLedger(items []*safetystockforecast.CappedSafetyStockLedger) []*OrderProposalItem {
	out := []*OrderProposalItem{}
	for _, itemValue := range items {
		derived := NewOrderProposalItem(itemValue.Code+"-copy", itemValue.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveOrderProposalItem(itemValue *OrderProposalItem) string {
	return safetystockforecast.SafetyStockPlanBucket(itemValue.NetVolume())
}
