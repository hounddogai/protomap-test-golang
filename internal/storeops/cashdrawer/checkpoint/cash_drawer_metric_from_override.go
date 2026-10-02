package checkpoint

import (
	taskoverrideitem "github.com/hounddogai/protomap-test-golang/internal/storeops/task/overrideitem"
)

func SummarizeTaskOverridesForMetric(items []*taskoverrideitem.TaskOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveCashDrawerMetricsFromOverride(items []*taskoverrideitem.TaskOverride) []*CashDrawerMetric {
	out := []*CashDrawerMetric{}
	for _, item := range items {
		derived := NewCashDrawerMetric(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchCashDrawerMetric(item *CashDrawerMetric) string {
	return taskoverrideitem.ClassifyTaskRule(item.NetExposure())
}
