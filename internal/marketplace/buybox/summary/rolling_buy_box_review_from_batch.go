package summary

import (
	listingqualitypreference "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/preference"
)

func SummarizeListingQualityBatchesForReview(items []*listingqualitypreference.ListingQualityBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveRollingBuyBoxReviewsFromBatch(items []*listingqualitypreference.ListingQualityBatch) []*RollingBuyBoxReview {
	out := []*RollingBuyBoxReview{}
	for _, item := range items {
		derived := NewRollingBuyBoxReview(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyRollingBuyBoxReview(item *RollingBuyBoxReview) string {
	return listingqualitypreference.ListingQualityProfileBucket(item.NetVolume())
}
