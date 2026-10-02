package preferenceestimate

import (
	preferenceallocation "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/allocation"
)

func SummarizePreferenceBaselinesForNotice(items []*preferenceallocation.PreferenceBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DerivePreferenceNoticesFromBaseline(items []*preferenceallocation.PreferenceBaseline) []*PreferenceNotice {
	out := []*PreferenceNotice{}
	for _, item := range items {
		derived := NewPreferenceNotice(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitPreferenceNotice(item *PreferenceNotice) float64 {
	return preferenceallocation.PreferenceAllocationWeight(4, true)
}
