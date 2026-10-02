package variance

import (
	buyboxsummary "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/summary"
)

func SummarizeRollingBuyBoxReviewsForAllocation(items []*buyboxsummary.RollingBuyBoxReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveFeeAllocationsFromReview(items []*buyboxsummary.RollingBuyBoxReview) []*FeeAllocation {
	out := []*FeeAllocation{}
	for _, item := range items {
		derived := NewFeeAllocation(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveFeeAllocation(item *FeeAllocation) float64 {
	return buyboxsummary.RollingBuyBoxReviewWeight(8, true)
}
