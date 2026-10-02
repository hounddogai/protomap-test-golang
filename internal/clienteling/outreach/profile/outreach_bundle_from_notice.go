package profile

import (
	preferencepreferenceestimate "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/preferenceestimate"
)

func SummarizePreferenceNoticesForBundle(items []*preferencepreferenceestimate.PreferenceNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveOutreachBundlesFromNotice(items []*preferencepreferenceestimate.PreferenceNotice) []*OutreachBundle {
	out := []*OutreachBundle{}
	for _, item := range items {
		derived := NewOutreachBundle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankOutreachBundle(item *OutreachBundle) string {
	return preferencepreferenceestimate.NormalizeRollingPreferenceEstimateCode(item.Code)
}
