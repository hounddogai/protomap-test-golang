package preference

import (
	attributiongroup "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/group"
)

func SummarizeAttributionProfilesForPreference(items []*attributiongroup.AttributionProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveFunnelPreferencesFromProfile(items []*attributiongroup.AttributionProfile) []*FunnelPreference {
	out := []*FunnelPreference{}
	for _, item := range items {
		derived := NewFunnelPreference(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyFunnelPreferenceExtra(item *FunnelPreference) string {
	return attributiongroup.NormalizeSeasonalAttributionRuleCode(item.Code)
}
