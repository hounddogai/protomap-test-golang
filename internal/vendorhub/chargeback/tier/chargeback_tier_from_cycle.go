package tier

import (
	disputecycle "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/cycle"
)

func SummarizeDisputeCyclesForTier(items []*disputecycle.DisputeCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveChargebackTiersFromCycle(items []*disputecycle.DisputeCycle) []*ChargebackTier {
	out := []*ChargebackTier{}
	for _, item := range items {
		derived := NewChargebackTier(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitChargebackTier(item *ChargebackTier) string {
	return disputecycle.ClassifyDisputeCycle(item.AdjustedVolume())
}
