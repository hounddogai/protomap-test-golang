package review

import (
	localizationtemplate "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/template"
)

func SummarizeCappedLocalizationTemplatesForReview(items []*localizationtemplate.CappedLocalizationTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveRollingLocalizationReviewsFromTemplate(items []*localizationtemplate.CappedLocalizationTemplate) []*RollingLocalizationReview {
	out := []*RollingLocalizationReview{}
	for _, item := range items {
		derived := NewRollingLocalizationReview(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeRollingLocalizationReview(item *RollingLocalizationReview) string {
	return localizationtemplate.ClassifyLocalizationGroup(item.NetExposure())
}
