package drawermilestone

import (
	taskrule "github.com/hounddogai/protomap-test-golang/internal/storeops/task/rule"
)

func SummarizeTaskEstimatesForRecord(items []*taskrule.TaskEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCashDrawerRecordsFromEstimate(items []*taskrule.TaskEstimate) []*CashDrawerRecord {
	out := []*CashDrawerRecord{}
	for _, item := range items {
		derived := NewCashDrawerRecord(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeCashDrawerRecord(item *CashDrawerRecord) string {
	return taskrule.TaskEstimateBucket(item.NetLoad())
}
