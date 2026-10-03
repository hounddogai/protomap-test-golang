package digest

import (
	wishlistmetric "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/metric"
)

func SummarizeWishlistMetricsForRecord(items []*wishlistmetric.WishlistMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveFallbackLookbookRecordsFromMetric(items []*wishlistmetric.WishlistMetric) []*FallbackLookbookRecord {
	out := []*FallbackLookbookRecord{}
	for _, item := range items {
		derived := NewFallbackLookbookRecord(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitFallbackLookbookRecord(item *FallbackLookbookRecord) float64 {
	return wishlistmetric.WishlistMetricWeight(1, true)
}
