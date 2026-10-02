package target

import (
	preferenceslot "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/slot"
)

func SummarizePreferenceSlotsForTarget(items []*preferenceslot.PreferenceSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFallbackLookbookTargetsFromSlot(items []*preferenceslot.PreferenceSlot) []*FallbackLookbookTarget {
	out := []*FallbackLookbookTarget{}
	for _, item := range items {
		derived := NewFallbackLookbookTarget(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}
