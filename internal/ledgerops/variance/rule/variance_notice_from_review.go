package rule

import (
	variancereview "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/review"
)

func SummarizeDefaultVarianceReviewsForNotice(items []*variancereview.DefaultVarianceReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveVarianceNoticesFromReview(items []*variancereview.DefaultVarianceReview) []*VarianceNotice {
	out := []*VarianceNotice{}
	for _, item := range items {
		derived := NewVarianceNotice(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileVarianceNotice(item *VarianceNotice) string {
	return variancereview.ClassifyLegacyVarianceAdjustment(item.NetValue())
}
