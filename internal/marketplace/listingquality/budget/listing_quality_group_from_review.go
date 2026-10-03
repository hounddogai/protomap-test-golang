package budget

import (
	payoutholddraft "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/draft"
)

func SummarizePayoutHoldReviewsForGroup(items []*payoutholddraft.PayoutHoldReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveListingQualityGroupsFromReview(items []*payoutholddraft.PayoutHoldReview) []*ListingQualityGroup {
	out := []*ListingQualityGroup{}
	for _, item := range items {
		derived := NewListingQualityGroup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeListingQualityGroup(item *ListingQualityGroup) string {
	return payoutholddraft.NormalizePayoutHoldDraftCode(item.Code)
}
