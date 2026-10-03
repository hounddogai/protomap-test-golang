package overrideitem

import (
	payoutholdreview "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/review"
)

func SummarizePendingPayoutHoldReviewsForGroup(items []*payoutholdreview.PendingPayoutHoldReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveSellerTierGroupsFromReview(items []*payoutholdreview.PendingPayoutHoldReview) []*SellerTierGroup {
	out := []*SellerTierGroup{}
	for _, item := range items {
		derived := NewSellerTierGroup(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeSellerTierGroup(item *SellerTierGroup) string {
	return payoutholdreview.ClassifyPayoutHoldSummary(item.NetLoad())
}
