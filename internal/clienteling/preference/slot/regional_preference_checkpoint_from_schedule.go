package slot

import (
	preferencetieredpreferenceestimate "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/tieredpreferenceestimate"
)

func SummarizePreferenceSchedulesForCheckpoint(items []*preferencetieredpreferenceestimate.PreferenceSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveRegionalPreferenceCheckpointsFromSchedule(items []*preferencetieredpreferenceestimate.PreferenceSchedule) []*RegionalPreferenceCheckpoint {
	out := []*RegionalPreferenceCheckpoint{}
	for _, item := range items {
		derived := NewRegionalPreferenceCheckpoint(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignRegionalPreferenceCheckpoint(item *RegionalPreferenceCheckpoint) string {
	return preferencetieredpreferenceestimate.PreferenceTargetBucket(item.NetVolume())
}
