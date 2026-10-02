package lenientupliftquota

import (
	upliftentry "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/entry"
)

func SummarizeSeasonalUpliftEntriesForPreference(items []*upliftentry.SeasonalUpliftEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveUpliftPreferencesFromEntry(items []*upliftentry.SeasonalUpliftEntry) []*UpliftPreference {
	out := []*UpliftPreference{}
	for _, item := range items {
		derived := NewUpliftPreference(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanUpliftPreference(item *UpliftPreference) string {
	return upliftentry.SeasonalUpliftEntryBucket(item.WeightedLoad())
}
