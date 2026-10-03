package exception

import (
	preferencetieredpreferenceestimate "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/tieredpreferenceestimate"
)

func SummarizePreferenceRollupsForEntry(items []*preferencetieredpreferenceestimate.PreferenceRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveOutreachEntriesFromRollup(items []*preferencetieredpreferenceestimate.PreferenceRollup) []*OutreachEntry {
	out := []*OutreachEntry{}
	for _, item := range items {
		derived := NewOutreachEntry(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeOutreachEntry(item *OutreachEntry) string {
	return preferencetieredpreferenceestimate.PreferenceTargetBucket(item.MeasuredValue())
}
