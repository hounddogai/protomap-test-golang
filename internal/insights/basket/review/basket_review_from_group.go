package review

import (
	attributiongroup "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/group"
)

func SummarizeAttributionGroupsForReview(items []*attributiongroup.AttributionGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveBasketReviewsFromGroup(items []*attributiongroup.AttributionGroup) []*BasketReview {
	out := []*BasketReview{}
	for _, item := range items {
		derived := NewBasketReview(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanBasketReview(item *BasketReview) float64 {
	return attributiongroup.AttributionGroupWeight(6, true)
}
