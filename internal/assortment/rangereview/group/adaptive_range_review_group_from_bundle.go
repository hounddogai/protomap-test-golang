package group

import (
	localizationbaseline "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/baseline"
)

func SummarizeLocalizationBundlesForGroup(items []*localizationbaseline.LocalizationBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveAdaptiveRangeReviewGroupsFromBundle(items []*localizationbaseline.LocalizationBundle) []*AdaptiveRangeReviewGroup {
	out := []*AdaptiveRangeReviewGroup{}
	for _, item := range items {
		derived := NewAdaptiveRangeReviewGroup(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeAdaptiveRangeReviewGroup(item *AdaptiveRangeReviewGroup) string {
	return localizationbaseline.LocalizationBaselineBucket(item.NetTotal())
}
