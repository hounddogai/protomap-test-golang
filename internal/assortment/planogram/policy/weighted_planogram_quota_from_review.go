package policy

import (
	localizationreview "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/review"
)

func SummarizeRollingLocalizationReviewsForQuota(items []*localizationreview.RollingLocalizationReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveWeightedPlanogramQuotasFromReview(items []*localizationreview.RollingLocalizationReview) []*WeightedPlanogramQuota {
	out := []*WeightedPlanogramQuota{}
	for _, item := range items {
		derived := NewWeightedPlanogramQuota(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeWeightedPlanogramQuota(item *WeightedPlanogramQuota) string {
	return localizationreview.RollingLocalizationReviewBucket(item.EffectiveValue())
}
