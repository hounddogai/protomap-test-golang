package adjustment

import (
	funnelledger "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/ledger"
)

func SummarizeFunnelCyclesForAdjustment(items []*funnelledger.FunnelCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveBasketAdjustmentsFromCycle(items []*funnelledger.FunnelCycle) []*BasketAdjustment {
	out := []*BasketAdjustment{}
	for _, item := range items {
		derived := NewBasketAdjustment(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeBasketAdjustment(item *BasketAdjustment) string {
	return funnelledger.ClassifyFunnelClaim(item.MeasuredValue())
}
