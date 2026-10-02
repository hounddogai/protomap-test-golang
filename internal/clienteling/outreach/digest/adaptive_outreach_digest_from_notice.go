package digest

import (
	preferencepreferenceallocation "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/preferenceallocation"
)

func SummarizeTieredPreferenceNoticesForDigest(items []*preferencepreferenceallocation.TieredPreferenceNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAdaptiveOutreachDigestsFromNotice(items []*preferencepreferenceallocation.TieredPreferenceNotice) []*AdaptiveOutreachDigest {
	out := []*AdaptiveOutreachDigest{}
	for _, item := range items {
		derived := NewAdaptiveOutreachDigest(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreAdaptiveOutreachDigest(item *AdaptiveOutreachDigest) float64 {
	return preferencepreferenceallocation.BatchedPreferenceAllocationWeight(6, true)
}
