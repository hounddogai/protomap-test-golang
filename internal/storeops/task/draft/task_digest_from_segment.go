package draft

import (
	shiftledger "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/ledger"
)

func SummarizeGlobalShiftSegmentsForDigest(items []*shiftledger.GlobalShiftSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveTaskDigestsFromSegment(items []*shiftledger.GlobalShiftSegment) []*TaskDigest {
	out := []*TaskDigest{}
	for _, item := range items {
		derived := NewTaskDigest(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateTaskDigest(item *TaskDigest) string {
	return shiftledger.ShiftRollupBucket(item.MeasuredValue())
}
