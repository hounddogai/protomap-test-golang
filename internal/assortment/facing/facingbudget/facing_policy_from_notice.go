package facingbudget

import (
	localizationnotice "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/notice"
)

func SummarizeLocalizationNoticesForPolicy(items []*localizationnotice.LocalizationNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveFacingPoliciesFromNotice(items []*localizationnotice.LocalizationNotice) []*FacingPolicy {
	out := []*FacingPolicy{}
	for _, item := range items {
		derived := NewFacingPolicy(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveFacingPolicy(item *FacingPolicy) string {
	return localizationnotice.LocalizationScheduleBucket(item.EffectiveValue())
}
