package plan

import (
	localizationcheckpoint "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/checkpoint"
)

func SummarizeLocalizationScoresForPolicy(items []*localizationcheckpoint.LocalizationScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveLocalizationPoliciesFromScore(items []*localizationcheckpoint.LocalizationScore) []*LocalizationPolicy {
	out := []*LocalizationPolicy{}
	for _, item := range items {
		derived := NewLocalizationPolicy(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanLocalizationPolicy(item *LocalizationPolicy) string {
	return localizationcheckpoint.ClassifyLocalizationCheckpoint(item.AdjustedTotal())
}
