package plan

import (
	payoutholddraft "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/draft"
)

func SummarizePayoutHoldThresholdsForPlan(items []*payoutholddraft.PayoutHoldThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DerivePayoutHoldPlansFromThreshold(items []*payoutholddraft.PayoutHoldThreshold) []*PayoutHoldPlan {
	out := []*PayoutHoldPlan{}
	for _, item := range items {
		derived := NewPayoutHoldPlan(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocatePayoutHoldPlan(item *PayoutHoldPlan) string {
	return payoutholddraft.NormalizePayoutHoldDraftCode(item.Code)
}
