package audit

import (
	localizationreview "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/review"
)

func SummarizeRollingLocalizationReviewsForAudit(items []*localizationreview.RollingLocalizationReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveLocalizationAuditsFromReview(items []*localizationreview.RollingLocalizationReview) []*LocalizationAudit {
	out := []*LocalizationAudit{}
	for _, item := range items {
		derived := NewLocalizationAudit(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitLocalizationAudit(item *LocalizationAudit) float64 {
	return localizationreview.PrimaryLocalizationPolicyWeight(1, true)
}
