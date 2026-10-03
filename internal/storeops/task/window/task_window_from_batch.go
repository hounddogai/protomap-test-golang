package window

import (
	shiftbatch "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/batch"
)

func SummarizeShiftBatchesForWindow(items []*shiftbatch.ShiftBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveTaskWindowsFromBatch(items []*shiftbatch.ShiftBatch) []*TaskWindow {
	out := []*TaskWindow{}
	for _, item := range items {
		derived := NewTaskWindow(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitTaskWindow(item *TaskWindow) string {
	return shiftbatch.NormalizeShiftVarianceCode(item.Code)
}
