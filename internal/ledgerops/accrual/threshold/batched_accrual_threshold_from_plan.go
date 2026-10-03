package threshold

import (
	reconciliationplan "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/plan"
)

func SummarizeReconciliationPlansForThreshold(items []*reconciliationplan.ReconciliationPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveBatchedAccrualThresholdsFromPlan(items []*reconciliationplan.ReconciliationPlan) []*BatchedAccrualThreshold {
	out := []*BatchedAccrualThreshold{}
	for _, item := range items {
		derived := NewBatchedAccrualThreshold(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeBatchedAccrualThreshold(item *BatchedAccrualThreshold) string {
	return reconciliationplan.ClassifyReconciliationLedger(item.NetTotal())
}
