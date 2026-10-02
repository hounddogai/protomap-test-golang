package assignment

import (
	rebatereview "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/review"
)

func SummarizeRebateReviewsForGroup(items []*rebatereview.RebateReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveChargebackGroupsFromReview(items []*rebatereview.RebateReview) []*ChargebackGroup {
	out := []*ChargebackGroup{}
	for _, item := range items {
		derived := NewChargebackGroup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyChargebackGroupExtra(item *ChargebackGroup) string {
	return rebatereview.NormalizeRebateReviewCode(item.Code)
}
