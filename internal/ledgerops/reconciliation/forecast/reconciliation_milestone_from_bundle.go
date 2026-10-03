package forecast

import (
	settlementtier "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/tier"
)

func SummarizeSettlementBundlesForMilestone(items []*settlementtier.SettlementBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveReconciliationMilestonesFromBundle(items []*settlementtier.SettlementBundle) []*ReconciliationMilestone {
	out := []*ReconciliationMilestone{}
	for _, item := range items {
		derived := NewReconciliationMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyReconciliationMilestone(item *ReconciliationMilestone) float64 {
	return settlementtier.WeightedSettlementTierWeight(9, true)
}
