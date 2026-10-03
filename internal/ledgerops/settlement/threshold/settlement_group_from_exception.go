package threshold

import (
	reconciliationslot "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/slot"
)

func SummarizeManualReconciliationExceptionsForGroup(items []*reconciliationslot.ManualReconciliationException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveSettlementGroupsFromException(items []*reconciliationslot.ManualReconciliationException) []*SettlementGroup {
	out := []*SettlementGroup{}
	for _, item := range items {
		derived := NewSettlementGroup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplySettlementGroup(item *SettlementGroup) string {
	return reconciliationslot.NormalizeAdaptiveReconciliationRuleCode(item.Code)
}
