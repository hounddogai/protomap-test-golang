package checkpoint

import (
	sellertieragreement "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/agreement"
)

func SummarizeSellerTierReviewsForEstimate(items []*sellertieragreement.SellerTierReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveScheduledBuyBoxEstimatesFromReview(items []*sellertieragreement.SellerTierReview) []*ScheduledBuyBoxEstimate {
	out := []*ScheduledBuyBoxEstimate{}
	for _, item := range items {
		derived := NewScheduledBuyBoxEstimate(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyScheduledBuyBoxEstimate(item *ScheduledBuyBoxEstimate) string {
	return sellertieragreement.SellerTierMetricBucket(item.ProjectedTotal())
}
