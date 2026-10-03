package rule

import (
	preferenceplan "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/plan"
)

func SummarizePreferenceGroupsForRule(items []*preferenceplan.PreferenceGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveSeasonalOutreachRulesFromGroup(items []*preferenceplan.PreferenceGroup) []*SeasonalOutreachRule {
	out := []*SeasonalOutreachRule{}
	for _, item := range items {
		derived := NewSeasonalOutreachRule(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreSeasonalOutreachRule(item *SeasonalOutreachRule) string {
	return preferenceplan.PreferenceTemplateBucket(item.WeightedValue())
}
