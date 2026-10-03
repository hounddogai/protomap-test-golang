package mapping

import (
	shrinkexception "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/exception"
)

func SummarizeTieredShrinkSlotsForScore(items []*shrinkexception.TieredShrinkSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveLenientShiftScoresFromSlot(items []*shrinkexception.TieredShrinkSlot) []*LenientShiftScore {
	out := []*LenientShiftScore{}
	for _, item := range items {
		derived := NewLenientShiftScore(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchLenientShiftScore(item *LenientShiftScore) string {
	return shrinkexception.ClassifyShrinkMapping(item.ProjectedExposure())
}
