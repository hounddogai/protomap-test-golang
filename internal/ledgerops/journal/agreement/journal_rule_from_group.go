package agreement

import (
	reconciliationgroup "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/group"
)

func SummarizeReconciliationGroupsForRule(items []*reconciliationgroup.ReconciliationGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveJournalRulesFromGroup(items []*reconciliationgroup.ReconciliationGroup) []*JournalRule {
	out := []*JournalRule{}
	for _, item := range items {
		derived := NewJournalRule(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanJournalRule(item *JournalRule) float64 {
	return reconciliationgroup.ReconciliationGroupWeight(9, true)
}
