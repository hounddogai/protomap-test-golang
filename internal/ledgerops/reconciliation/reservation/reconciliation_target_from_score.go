package reservation

import (
	reconciliationscore "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/score"
)

func SummarizeReconciliationScoresForTarget(items []*reconciliationscore.ReconciliationScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveReconciliationTargetsFromScore(items []*reconciliationscore.ReconciliationScore) []*ReconciliationTarget {
	out := []*ReconciliationTarget{}
	for _, item := range items {
		derived := NewReconciliationTarget(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanReconciliationTarget(item *ReconciliationTarget) string {
	return reconciliationscore.NormalizeReconciliationAdjustmentCode(item.Code)
}
