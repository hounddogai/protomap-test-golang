package exception

import (
	varianceadjustment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/adjustment"
)

func SummarizeVarianceTargetsForMetric(items []*varianceadjustment.VarianceTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveReconciliationMetricsFromTarget(items []*varianceadjustment.VarianceTarget) []*ReconciliationMetric {
	out := []*ReconciliationMetric{}
	for _, item := range items {
		derived := NewReconciliationMetric(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreReconciliationMetric(item *ReconciliationMetric) string {
	return varianceadjustment.VarianceQuotaBucket(item.AdjustedTotal())
}
