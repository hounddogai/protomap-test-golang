package template

import (
	payoutholdpolicy "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/policy"
)

func SummarizePayoutHoldTargetsForEstimate(items []*payoutholdpolicy.PayoutHoldTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveBuyBoxEstimatesFromTarget(items []*payoutholdpolicy.PayoutHoldTarget) []*BuyBoxEstimate {
	out := []*BuyBoxEstimate{}
	for _, item := range items {
		derived := NewBuyBoxEstimate(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileBuyBoxEstimate(item *BuyBoxEstimate) string {
	return payoutholdpolicy.PayoutHoldTargetBucket(item.EffectiveLoad())
}
