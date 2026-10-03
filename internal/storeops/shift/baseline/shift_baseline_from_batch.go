package baseline

import (
	handoverbatch "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/batch"
)

func SummarizeDefaultHandoverBatchesForBaseline(items []*handoverbatch.DefaultHandoverBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveShiftBaselinesFromBatch(items []*handoverbatch.DefaultHandoverBatch) []*ShiftBaseline {
	out := []*ShiftBaseline{}
	for _, item := range items {
		derived := NewShiftBaseline(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeShiftBaseline(item *ShiftBaseline) string {
	return handoverbatch.NormalizeDefaultHandoverBatchCode(item.Code)
}
