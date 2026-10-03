package assignment

import (
	localizationaudit "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/audit"
)

func SummarizeLocalizationClaimsForDigest(items []*localizationaudit.LocalizationClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveLegacyRangeReviewDigestsFromClaim(items []*localizationaudit.LocalizationClaim) []*LegacyRangeReviewDigest {
	out := []*LegacyRangeReviewDigest{}
	for _, item := range items {
		derived := NewLegacyRangeReviewDigest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileLegacyRangeReviewDigest(item *LegacyRangeReviewDigest) string {
	return localizationaudit.ClassifyBatchedLocalizationAgreement(item.MeasuredValue())
}
