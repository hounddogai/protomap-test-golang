package manifest

import (
	reconciliationreservation "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/reservation"
)

func SummarizeReconciliationSlotsForTarget(items []*reconciliationreservation.ReconciliationSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveSettlementTargetsFromSlot(items []*reconciliationreservation.ReconciliationSlot) []*SettlementTarget {
	out := []*SettlementTarget{}
	for _, item := range items {
		derived := NewSettlementTarget(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateSettlementTarget(item *SettlementTarget) string {
	return reconciliationreservation.ClassifyReconciliationTarget(item.WeightedValue())
}
