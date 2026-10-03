package policy

import (
	settlementmapping "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/mapping"
)

func SummarizeSettlementBudgetsForPolicy(items []*settlementmapping.SettlementBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveRollingSettlementPoliciesFromBudget(items []*settlementmapping.SettlementBudget) []*RollingSettlementPolicy {
	out := []*RollingSettlementPolicy{}
	for _, item := range items {
		derived := NewRollingSettlementPolicy(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyRollingSettlementPolicy(item *RollingSettlementPolicy) string {
	return settlementmapping.ClassifySettlementMapping(item.NetTotal())
}
