package reservation

import (
	reconciliationscore "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/score"
)

func SummarizeReconciliationAdjustmentsForException(items []*reconciliationscore.ReconciliationAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveJournalExceptionsFromAdjustment(items []*reconciliationscore.ReconciliationAdjustment) []*JournalException {
	out := []*JournalException{}
	for _, item := range items {
		derived := NewJournalException(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleJournalException(item *JournalException) string {
	return reconciliationscore.ClassifyReconciliationAdjustment(item.EffectiveExposure())
}
