package summary

import (
	lookbooklookbookcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/lookbookcheckpoint"
)

func SummarizeCappedLookbookCheckpointsForNotice(items []*lookbooklookbookcheckpoint.CappedLookbookCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRollingPreferenceNoticesFromCheckpoint(items []*lookbooklookbookcheckpoint.CappedLookbookCheckpoint) []*RollingPreferenceNotice {
	out := []*RollingPreferenceNotice{}
	for _, item := range items {
		derived := NewRollingPreferenceNotice(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveRollingPreferenceNotice(item *RollingPreferenceNotice) string {
	return lookbooklookbookcheckpoint.ClassifyCappedLookbookCheckpoint(item.MeasuredValue())
}
