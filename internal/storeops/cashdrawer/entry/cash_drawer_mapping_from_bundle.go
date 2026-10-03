package entry

import (
	taskbundle "github.com/hounddogai/protomap-test-golang/internal/storeops/task/bundle"
)

func SummarizeBatchedTaskBundlesForMapping(items []*taskbundle.BatchedTaskBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveCashDrawerMappingsFromBundle(items []*taskbundle.BatchedTaskBundle) []*CashDrawerMapping {
	out := []*CashDrawerMapping{}
	for _, item := range items {
		derived := NewCashDrawerMapping(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateCashDrawerMapping(item *CashDrawerMapping) string {
	return taskbundle.ClassifyTaskSlot(item.EffectiveVolume())
}
