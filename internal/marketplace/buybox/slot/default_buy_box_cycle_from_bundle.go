package slot

import (
	commissionallocation "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/allocation"
)

func SummarizeLegacyCommissionBundlesForCycle(items []*commissionallocation.LegacyCommissionBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveDefaultBuyBoxCyclesFromBundle(items []*commissionallocation.LegacyCommissionBundle) []*DefaultBuyBoxCycle {
	out := []*DefaultBuyBoxCycle{}
	for _, item := range items {
		derived := NewDefaultBuyBoxCycle(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateDefaultBuyBoxCycle(item *DefaultBuyBoxCycle) string {
	return commissionallocation.NormalizeLegacyCommissionBundleCode(item.Code)
}
