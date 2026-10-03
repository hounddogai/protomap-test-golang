package review

import (
	wishlistmetric "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/metric"
)

func SummarizeWishlistMetricsForReview(items []*wishlistmetric.WishlistMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveOutreachReviewsFromMetric(items []*wishlistmetric.WishlistMetric) []*OutreachReview {
	out := []*OutreachReview{}
	for _, item := range items {
		derived := NewOutreachReview(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchOutreachReview(item *OutreachReview) float64 {
	return wishlistmetric.WishlistMetricWeight(2, true)
}
