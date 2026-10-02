package review

import (
	sellertierentry "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/entry"
)

func SummarizePendingSellerTierWindowsForReview(items []*sellertierentry.PendingSellerTierWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveBuyBoxReviewsFromWindow(items []*sellertierentry.PendingSellerTierWindow) []*BuyBoxReview {
	out := []*BuyBoxReview{}
	for _, item := range items {
		derived := NewBuyBoxReview(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectBuyBoxReview(item *BuyBoxReview) string {
	return sellertierentry.PendingSellerTierWindowBucket(item.MeasuredValue())
}
