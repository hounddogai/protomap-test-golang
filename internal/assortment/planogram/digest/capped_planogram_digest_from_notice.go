package digest

import (
	localizationnotice "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/notice"
)

func SummarizeLocalizationNoticesForDigest(items []*localizationnotice.LocalizationNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveCappedPlanogramDigestsFromNotice(items []*localizationnotice.LocalizationNotice) []*CappedPlanogramDigest {
	out := []*CappedPlanogramDigest{}
	for _, item := range items {
		derived := NewCappedPlanogramDigest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreCappedPlanogramDigest(item *CappedPlanogramDigest) string {
	return localizationnotice.LocalizationScheduleBucket(item.WeightedValue())
}
